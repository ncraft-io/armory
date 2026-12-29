package handlers

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/segmentio/ksuid"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var catalogID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,190}$`)

func domainReference(tx *gorm.DB, entity interface{}, id, domain string) error {
	if id == "" {
		return core.NewInvalidArgumentError("reference id required")
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(entity, "id = ? AND domain = ?", id, domain).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return core.NewInvalidArgumentError("reference must exist in the same domain")
	} else if err != nil {
		return err
	}
	return nil
}
func (s *authingServer) adminDB(ctx context.Context) (*gorm.DB, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.DB.WithContext(ctx), nil
}
func validateCatalog(tx *gorm.DB, value interface{}) error {
	switch v := value.(type) {
	case *auth.Role:
		if len(v.Policies) > 0 {
			return core.NewInvalidArgumentError("use policyIds to reference stored policies")
		}
		if len(v.PolicyIds) > 256 {
			return core.NewInvalidArgumentError("too many policies")
		}
		for _, id := range v.PolicyIds {
			if err := domainReference(tx, &auth.Policy{}, id, v.Domain); err != nil {
				return err
			}
		}
	case *auth.Policy:
		if err := authing.ValidatePolicy(v); err != nil {
			return err
		}
		for _, p := range v.Permissions {
			if p.Resource == "*" {
				continue
			}
			var r auth.Resource
			if err := domainReference(tx, &r, p.Resource, v.Domain); err != nil {
				return err
			}
			if p.Action != "*" && !slices.Contains(r.Actions, p.Action) {
				return core.NewInvalidArgumentError("action not registered on resource")
			}
		}
		for _, sub := range v.Subjects {
			var target interface{} = &auth.User{}
			if sub.Type == "group" {
				target = &auth.Group{}
			}
			if err := domainReference(tx, target, sub.Id, v.Domain); err != nil {
				return err
			}
		}
	case *auth.Binding:
		if err := domainReference(tx, &auth.Role{}, v.RoleId, v.Domain); err != nil {
			return err
		}
		var target interface{}
		switch v.SubjectType {
		case "user":
			target = &auth.User{}
		case "group":
			target = &auth.Group{}
		case "employee":
			target = &auth.Employee{}
		case "company", "department":
			target = &auth.OrgUnit{}
		case "position":
			target = &auth.Position{}
		default:
			return core.NewInvalidArgumentError("unsupported subject type")
		}
		if err := domainReference(tx, target, v.SubjectId, v.Domain); err != nil {
			return err
		}
		if v.Resource != "*" {
			if err := domainReference(tx, &auth.Resource{}, v.Resource, v.Domain); err != nil {
				return err
			}
		}
		return validateGrant(tx, v)
	case *auth.Group:
		actor, err := authing.Current(tx.Statement.Context)
		if err != nil {
			return err
		}
		if slices.Contains(v.UserIds, actor.User.Id) {
			var n int64
			if err := tx.Model(&auth.Binding{}).Where("subject_type = ? AND subject_id = ?", "group", v.Id).Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				var old auth.Group
				if err := domainReference(tx, &old, v.Id, v.Domain); err != nil {
					return err
				}
				if !slices.Contains(old.UserIds, actor.User.Id) {
					return forbidden()
				}
			}
		}
		if len(v.UserIds) > 1000 {
			return core.NewInvalidArgumentError("too many group members")
		}
		for _, id := range v.UserIds {
			if err := domainReference(tx, &auth.User{}, id, v.Domain); err != nil {
				return err
			}
		}
	case *auth.Resource:
		d, err := authing.LoadDirectory(tx, v.Domain, true)
		if err != nil {
			return err
		}
		if (d.Managed() || v.Application != "" || v.Environment != "") && d.App(v.Application, v.Environment) == nil {
			return bad("registered deployment required")
		}
		if !slices.Contains([]string{"system", "database", "table", "query", "page", "form"}, v.Kind) || !strings.HasPrefix(v.Id, v.Kind+":") || len(v.Actions) == 0 || len(v.Actions) > 128 {
			return core.NewInvalidArgumentError("invalid resource kind, id or actions")
		}
		for _, action := range v.Actions {
			if !catalogID.MatchString(action) || strings.ContainsAny(action, ":/") {
				return core.NewInvalidArgumentError("invalid resource action")
			}
		}
	}
	return nil
}

// References are checked before deletion so reusing an ID cannot revive grants.
func deleteCatalog(tx *gorm.DB, kind, id string, value interface{}) error {
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(value, "id = ?", id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return core.NewNotFoundError("authorization object not found")
	} else if err != nil {
		return err
	}
	if err := authing.CheckDataReference(tx, kind, id); err != nil {
		return err
	}
	if kind == "binding" {
		if err := protectOwnGrant(tx, value.(*auth.Binding).Domain, kind, id); err != nil {
			return err
		}
		if err := tx.Where("binding_id = ?", id).Delete(&authing.GrantMember{}).Error; err != nil {
			return err
		}
	} else {
		entity, ok := value.(interface{ GetDomain() string })
		if !ok {
			return forbidden()
		}
		refs, err := catalogReferences(tx, entity.GetDomain(), kind, id)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return bad("authorization references must be removed first")
		}
		if policy, ok := value.(*auth.Policy); ok {
			var count int64
			if err := tx.Model(&authing.PolicyDraft{}).Where("id=?", id).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return revisionConflict()
			}
			if err := snapshotPolicy(tx, policy, "baseline", true); err != nil {
				return err
			}
		}
	}
	return tx.Delete(value, "id = ?", id).Error
}

func (s *authingServer) CreateRole(ctx context.Context, in *pb.CreateRoleRequest) (*auth.Role, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Role == nil {
		return nil, core.NewInvalidArgumentError("role required")
	}
	v := proto.Clone(in.Role).(*auth.Role)
	if v.Id == "" {
		v.Id = ksuid.New().String()
	}
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "create_role", v.Id, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&auth.Role{}).Where("id = ?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return core.NewAlreadyExistsError("role already exists")
		}
		v.CreateTime = core.Now()
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Create(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) UpdateRole(ctx context.Context, in *pb.UpdateRoleRequest) (*auth.Role, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Role == nil {
		return nil, core.NewInvalidArgumentError("role required")
	}
	v := proto.Clone(in.Role).(*auth.Role)
	if in.Id == "" || (v.Id != "" && v.Id != in.Id) {
		return nil, core.NewInvalidArgumentError("id differs from request")
	}
	v.Id = in.Id
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "update_role", v.Id, func(tx *gorm.DB) error {
		var old auth.Role
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", v.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return core.NewNotFoundError("role not found")
		} else if err != nil {
			return err
		}
		if err := protectOwnGrant(tx, old.Domain, "role", old.Id); err != nil {
			return err
		}
		if old.Domain != v.Domain {
			return core.NewInvalidArgumentError("domain is immutable")
		}
		v.CreateTime = old.CreateTime
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Model(v).Select("*").Omit("id").Updates(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) GetRole(ctx context.Context, in *pb.GetRoleRequest) (*auth.Role, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	var v auth.Role
	if err = tx.First(&v, "id = ?", in.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("role not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &v, nil
}
func (s *authingServer) ListRoles(ctx context.Context, in *pb.ListRolesRequest) (*pb.ListRolesResponse, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	var values []*auth.Role
	total, next, err := listPage(tx.Model(&auth.Role{}).Where("domain = ?", in.Domain), in, &values)
	if err != nil {
		return nil, err
	}
	return &pb.ListRolesResponse{Roles: values, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) DeleteRole(ctx context.Context, in *pb.DeleteRoleRequest) (*core.Null, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	err = authing.Mutate(tx, "delete_role", in.Id, func(tx *gorm.DB) error { return deleteCatalog(tx, "role", in.Id, &auth.Role{}) })
	return &core.Null{}, err
}

func (s *authingServer) CreatePolicy(ctx context.Context, in *pb.CreatePolicyRequest) (*auth.Policy, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Policy == nil {
		return nil, core.NewInvalidArgumentError("policy required")
	}
	v := proto.Clone(in.Policy).(*auth.Policy)
	if v.Id == "" {
		v.Id = ksuid.New().String()
	}
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "create_policy", v.Id, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&auth.Policy{}).Where("id = ?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return core.NewAlreadyExistsError("policy already exists")
		}
		if v.Revision != 0 {
			return bad("unexpected revision")
		}
		v.Revision = 1
		v.CreateTime = core.Now()
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		if err := reservePolicy(tx, v.Id); err != nil {
			return err
		}
		if err := tx.Model(&authing.PolicyDraft{}).Where("id=?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return revisionConflict()
		}
		if err := tx.Create(v).Error; err != nil {
			return err
		}
		return snapshotPolicy(tx, v, "create", false)
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) UpdatePolicy(ctx context.Context, in *pb.UpdatePolicyRequest) (*auth.Policy, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Policy == nil {
		return nil, core.NewInvalidArgumentError("policy required")
	}
	v := proto.Clone(in.Policy).(*auth.Policy)
	if in.Id == "" || (v.Id != "" && v.Id != in.Id) {
		return nil, core.NewInvalidArgumentError("id differs from request")
	}
	v.Id = in.Id
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "update_policy", v.Id, func(tx *gorm.DB) error {
		var old auth.Policy
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", v.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return core.NewNotFoundError("policy not found")
		} else if err != nil {
			return err
		}
		if err := protectOwnGrant(tx, old.Domain, "policy", old.Id); err != nil {
			return err
		}
		if old.Domain != v.Domain {
			return core.NewInvalidArgumentError("domain is immutable")
		}
		// Old clients omit disabled and must not reactivate a retired policy.
		if old.Disabled != v.Disabled {
			return bad("use policy revision management to change activation")
		}
		if old.Revision != v.Revision {
			return core.NewAlreadyExistsError("policy revision conflict")
		}
		if err := snapshotPolicy(tx, &old, "baseline", true); err != nil {
			return err
		}
		v.Revision++
		v.CreateTime = old.CreateTime
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		r := tx.Model(v).Where("COALESCE(revision,0) = ?", old.Revision).Select("*").Omit("id").Updates(v)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return core.NewAlreadyExistsError("policy revision conflict")
		}
		return snapshotPolicy(tx, v, "update", false)
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) GetPolicy(ctx context.Context, in *pb.GetPolicyRequest) (*auth.Policy, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	var v auth.Policy
	if err = tx.First(&v, "id = ?", in.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("policy not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &v, nil
}
func (s *authingServer) ListPolicies(ctx context.Context, in *pb.ListPoliciesRequest) (*pb.ListPoliciesResponse, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	var values []*auth.Policy
	total, next, err := listPage(tx.Model(&auth.Policy{}).Where("domain = ?", in.Domain), in, &values)
	if err != nil {
		return nil, err
	}
	return &pb.ListPoliciesResponse{Policies: values, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) DeletePolicy(ctx context.Context, in *pb.DeletePolicyRequest) (*core.Null, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	err = authing.Mutate(tx, "delete_policy", in.Id, func(tx *gorm.DB) error { return deleteCatalog(tx, "policy", in.Id, &auth.Policy{}) })
	return &core.Null{}, err
}

func (s *authingServer) grantProof(tx *gorm.DB, b *auth.Binding) error {
	proof := b.Proof
	b.Proof = ""
	m, err := s.security()
	if err != nil {
		return err
	}
	if !m.Config.StepUpGrants {
		return nil
	}
	p, err := authing.Current(tx.Statement.Context)
	if err != nil {
		return err
	}
	parts := []string{b.RoleId, b.SubjectType, b.SubjectId, b.CompanyId, b.Resource}
	for _, id := range parts {
		if strings.ContainsRune(id, '@') {
			return bad("invalid grant target")
		}
	}
	return m.ConsumeStepUp(tx, p, proof, b.Application, "grant_role", strings.Join(parts, "@"))
}

func bindingScope(v *auth.Binding) authing.Scope {
	return authing.Scope{CompanyID: v.CompanyId, EmployeeID: v.EmployeeId, Application: v.Application, Environment: v.Environment}
}

// Resolve scope after validation (or loading the deleted binding), in the
// same transaction as the grant and its pinned members.
func mutateBinding(db *gorm.DB, op string, v *auth.Binding, change func(*gorm.DB) error) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := change(tx); err != nil {
			return err
		}
		return authing.RecordScopedChange(tx, op, v.Id, bindingScope(v))
	})
}

func (s *authingServer) CreateBinding(ctx context.Context, in *pb.CreateBindingRequest) (*auth.Binding, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	actor, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if !actor.User.IsAdmin && (in.GetBinding().GetDelegationId() == "" || in.GetBinding().GetDomain() != actor.User.Domain) {
		return nil, forbidden()
	}
	tx := m.DB.WithContext(ctx)
	if in == nil || in.Binding == nil {
		return nil, core.NewInvalidArgumentError("binding required")
	}
	v := proto.Clone(in.Binding).(*auth.Binding)
	if v.Id == "" {
		v.Id = ksuid.New().String()
	}
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = mutateBinding(tx, "create_binding", v, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&auth.Binding{}).Where("id = ?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return core.NewAlreadyExistsError("binding already exists")
		}
		v.CreateTime = core.Now()
		v.UpdateTime = core.Now()
		if err := s.grantProof(tx, v); err != nil {
			return err
		}
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Create(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) UpdateBinding(ctx context.Context, in *pb.UpdateBindingRequest) (*auth.Binding, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Binding == nil {
		return nil, core.NewInvalidArgumentError("binding required")
	}
	v := proto.Clone(in.Binding).(*auth.Binding)
	if in.Id == "" || (v.Id != "" && v.Id != in.Id) {
		return nil, core.NewInvalidArgumentError("id differs from request")
	}
	v.Id = in.Id
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = mutateBinding(tx, "update_binding", v, func(tx *gorm.DB) error {
		var old auth.Binding
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", v.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return core.NewNotFoundError("binding not found")
		} else if err != nil {
			return err
		}
		if err := protectOwnGrant(tx, old.Domain, "binding", old.Id); err != nil {
			return err
		}
		if old.Domain != v.Domain {
			return core.NewInvalidArgumentError("domain is immutable")
		}
		v.CreateTime = old.CreateTime
		v.UpdateTime = core.Now()
		if err := s.grantProof(tx, v); err != nil {
			return err
		}
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		if previous := bindingScope(&old); previous != bindingScope(v) {
			if err := authing.RecordScopedChange(tx, "withdraw_binding", v.Id, previous); err != nil {
				return err
			}
		}
		return tx.Model(v).Select("*").Omit("id").Updates(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) GetBinding(ctx context.Context, in *pb.GetBindingRequest) (*auth.Binding, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	var v auth.Binding
	if err = tx.First(&v, "id = ?", in.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("binding not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &v, nil
}
func (s *authingServer) ListBindings(ctx context.Context, in *pb.ListBindingsRequest) (*pb.ListBindingsResponse, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	var values []*auth.Binding
	total, next, err := listPage(tx.Model(&auth.Binding{}).Where("domain = ?", in.Domain), in, &values)
	if err != nil {
		return nil, err
	}
	return &pb.ListBindingsResponse{Bindings: values, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) DeleteBinding(ctx context.Context, in *pb.DeleteBindingRequest) (*core.Null, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	v := &auth.Binding{}
	err = mutateBinding(tx, "delete_binding", v, func(tx *gorm.DB) error { return deleteCatalog(tx, "binding", in.Id, v) })
	return &core.Null{}, err
}

func (s *authingServer) CreateResource(ctx context.Context, in *pb.CreateResourceRequest) (*auth.Resource, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Resource == nil {
		return nil, core.NewInvalidArgumentError("resource required")
	}
	v := proto.Clone(in.Resource).(*auth.Resource)
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "create_resource", v.Id, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&auth.Resource{}).Where("id = ?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return core.NewAlreadyExistsError("resource already exists")
		}
		v.CreateTime = core.Now()
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Create(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) UpdateResource(ctx context.Context, in *pb.UpdateResourceRequest) (*auth.Resource, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Resource == nil {
		return nil, core.NewInvalidArgumentError("resource required")
	}
	v := proto.Clone(in.Resource).(*auth.Resource)
	if in.Id == "" || (v.Id != "" && v.Id != in.Id) {
		return nil, core.NewInvalidArgumentError("id differs from request")
	}
	v.Id = in.Id
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "update_resource", v.Id, func(tx *gorm.DB) error {
		var old auth.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", v.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return core.NewNotFoundError("resource not found")
		} else if err != nil {
			return err
		}
		if old.Domain != v.Domain {
			return core.NewInvalidArgumentError("domain is immutable")
		}
		if old.Application != "" && (old.Application != v.Application || old.Environment != v.Environment) {
			return bad("resource deployment is immutable")
		}
		v.CreateTime = old.CreateTime
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Model(v).Select("*").Omit("id").Updates(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) GetResource(ctx context.Context, in *pb.GetResourceRequest) (*auth.Resource, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	var v auth.Resource
	if err = tx.First(&v, "id = ?", in.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("resource not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &v, nil
}
func (s *authingServer) ListResources(ctx context.Context, in *pb.ListResourcesRequest) (*pb.ListResourcesResponse, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	var values []*auth.Resource
	total, next, err := listPage(tx.Model(&auth.Resource{}).Where("domain = ?", in.Domain), in, &values)
	if err != nil {
		return nil, err
	}
	return &pb.ListResourcesResponse{Resources: values, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) DeleteResource(ctx context.Context, in *pb.DeleteResourceRequest) (*core.Null, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	err = authing.Mutate(tx, "delete_resource", in.Id, func(tx *gorm.DB) error { return deleteCatalog(tx, "resource", in.Id, &auth.Resource{}) })
	return &core.Null{}, err
}

func (s *authingServer) CreateGroup(ctx context.Context, in *pb.CreateGroupRequest) (*auth.Group, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Group == nil {
		return nil, core.NewInvalidArgumentError("group required")
	}
	v := proto.Clone(in.Group).(*auth.Group)
	if v.Id == "" {
		v.Id = ksuid.New().String()
	}
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "create_group", v.Id, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&auth.Group{}).Where("id = ?", v.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return core.NewAlreadyExistsError("group already exists")
		}
		v.CreateTime = core.Now()
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Create(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) UpdateGroup(ctx context.Context, in *pb.UpdateGroupRequest) (*auth.Group, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Group == nil {
		return nil, core.NewInvalidArgumentError("group required")
	}
	v := proto.Clone(in.Group).(*auth.Group)
	if in.Id == "" || (v.Id != "" && v.Id != in.Id) {
		return nil, core.NewInvalidArgumentError("id differs from request")
	}
	v.Id = in.Id
	if !catalogID.MatchString(v.Id) || len(v.Domain) > 128 || strings.ContainsRune(v.Domain, 0) {
		return nil, core.NewInvalidArgumentError("invalid id or domain")
	}
	err = authing.Mutate(tx, "update_group", v.Id, func(tx *gorm.DB) error {
		var old auth.Group
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", v.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return core.NewNotFoundError("group not found")
		} else if err != nil {
			return err
		}
		if old.Domain != v.Domain {
			return core.NewInvalidArgumentError("domain is immutable")
		}
		actor, err := authing.Current(tx.Statement.Context)
		if err != nil {
			return err
		}
		if slices.Contains(old.UserIds, actor.User.Id) != slices.Contains(v.UserIds, actor.User.Id) {
			return forbidden()
		}
		v.CreateTime = old.CreateTime
		v.UpdateTime = core.Now()
		if err := validateCatalog(tx, v); err != nil {
			return err
		}
		return tx.Model(v).Select("*").Omit("id").Updates(v).Error
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *authingServer) GetGroup(ctx context.Context, in *pb.GetGroupRequest) (*auth.Group, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	var v auth.Group
	if err = tx.First(&v, "id = ?", in.Id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("group not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &v, nil
}
func (s *authingServer) ListGroups(ctx context.Context, in *pb.ListGroupsRequest) (*pb.ListGroupsResponse, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	var values []*auth.Group
	total, next, err := listPage(tx.Model(&auth.Group{}).Where("domain = ?", in.Domain), in, &values)
	if err != nil {
		return nil, err
	}
	return &pb.ListGroupsResponse{Groups: values, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) DeleteGroup(ctx context.Context, in *pb.DeleteGroupRequest) (*core.Null, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("id required")
	}
	err = authing.Mutate(tx, "delete_group", in.Id, func(tx *gorm.DB) error { return deleteCatalog(tx, "group", in.Id, &auth.Group{}) })
	return &core.Null{}, err
}
