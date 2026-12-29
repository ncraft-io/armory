package handlers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *authingServer) SimulatePolicy(ctx context.Context, in *pb.SimulatePolicyRequest) (*auth.AccessDecision, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.SimulatePolicy(ctx, in.GetInput())
}

func snapshotPolicy(tx *gorm.DB, p *auth.Policy, reason string, baseline bool) error {
	raw, err := jsoniter.Marshal(p)
	if err != nil {
		return err
	}
	actor, err := authing.Current(tx.Statement.Context)
	if err != nil {
		return err
	}
	rec := authing.PolicyRevision{ID: p.Id, Domain: p.Domain, Revision: p.Revision, ActorID: actor.User.Id, ChangeTime: time.Now().UTC(), Reason: reason, Snapshot: raw}
	if baseline {
		rec.ActorID = ""
		if p.UpdateTime != nil {
			rec.ChangeTime = p.UpdateTime.ToTime()
		}
		tx = tx.Clauses(clause.OnConflict{DoNothing: true})
	}
	return tx.Create(&rec).Error
}

func loadPolicySnapshot(raw []byte, domain, id string, revision int64) (*auth.Policy, error) {
	var p auth.Policy
	if jsoniter.Unmarshal(raw, &p) != nil || p.Id != id || p.Domain != domain || p.Revision != revision {
		return nil, core.NewUnavailableError("invalid policy snapshot")
	}
	return &p, nil
}

func revisionConflict() error { return core.NewAlreadyExistsError("policy revision conflict") }

func reservePolicy(tx *gorm.DB, id string) error {
	var n int64
	if err := tx.Model(&authing.PolicyRevision{}).Where("id=?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return revisionConflict()
	}
	return nil
}

// These paths share the same immutable revision trail as the original CRUD
// methods. A rollback publishes new state without overwriting prior evidence.
func (s *authingServer) RevisePolicy(ctx context.Context, in *pb.RevisePolicyRequest) (*auth.Policy, error) {
	actor, err := authing.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	q := in.GetInput()
	if q == nil || !catalogID.MatchString(q.Id) || q.Domain == "" || len(q.Reason) > 512 || strings.TrimSpace(q.Reason) == "" || q.Revision < 0 || q.DraftRevision < 0 {
		return nil, bad("policy id, domain, revision and reason required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	var result *auth.Policy
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, q.Domain, true)
		if err != nil {
			return err
		}
		if !d.Enabled() {
			return forbidden()
		}
		var current auth.Policy
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id=?", q.Id).Error
		exists := err == nil
		if !exists && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if exists && current.Domain != q.Domain {
			return forbidden()
		}
		if current.Revision != q.Revision {
			return revisionConflict()
		}
		if !exists {
			if err = reservePolicy(tx, q.Id); err != nil {
				return err
			}
		}
		var draft authing.PolicyDraft
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&draft, "id=?", q.Id).Error
		haveDraft := err == nil
		if !haveDraft && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		err = nil // A missing draft is valid for disabling or rolling back a publication.
		if haveDraft && draft.Domain != q.Domain {
			return forbidden()
		}
		if draft.Revision != q.DraftRevision {
			return revisionConflict()
		}
		if q.Operation == "draft" {
			if q.Policy == nil || q.Policy.Id != "" && q.Policy.Id != q.Id || q.Policy.Domain != "" && q.Policy.Domain != q.Domain {
				return bad("policy identity mismatch")
			}
			v := proto.Clone(q.Policy).(*auth.Policy)
			v.Id, v.Domain, v.Revision = q.Id, q.Domain, draft.Revision+1
			v.CreateTime, v.UpdateTime = nil, nil
			if err := validateCatalog(tx, v); err != nil {
				return err
			}
			body, err := jsoniter.Marshal(v)
			if err != nil {
				return err
			}
			row := authing.PolicyDraft{ID: q.Id, Domain: q.Domain, ActorID: actor.Id, Revision: v.Revision, Base: current.Revision, Snapshot: body}
			if haveDraft {
				res := tx.Model(&row).Where("revision=?", draft.Revision).Select("*").Omit("id").Updates(&row)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected != 1 {
					return revisionConflict()
				}
			} else if err := tx.Create(&row).Error; err != nil {
				return err
			}
			result = v
			return authing.RecordChange(tx, "draft_policy", q.Id)
		}
		if err := protectOwnGrant(tx, q.Domain, "policy", q.Id); err != nil {
			return err
		}
		var v *auth.Policy
		switch q.Operation {
		case "publish":
			if !haveDraft || draft.Base != current.Revision {
				return revisionConflict()
			}
			v, err = loadPolicySnapshot(draft.Snapshot, q.Domain, q.Id, q.DraftRevision)
		case "rollback":
			if !exists || q.SourceRevision <= 0 || q.SourceRevision >= q.Revision {
				return bad("earlier version required")
			}
			var previous authing.PolicyRevision
			if err = tx.First(&previous, "id=? AND domain=? AND revision=?", q.Id, q.Domain, q.SourceRevision).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return revisionConflict()
				}
				return err
			}
			v, err = loadPolicySnapshot(previous.Snapshot, q.Domain, q.Id, q.SourceRevision)
		case "disable":
			if !exists || current.Disabled {
				return revisionConflict()
			}
			v = proto.Clone(&current).(*auth.Policy)
			v.Disabled = true
		default:
			return bad("invalid policy operation")
		}
		if err != nil {
			return err
		}
		v.Revision = current.Revision + 1
		v.UpdateTime = core.Now()
		v.CreateTime = current.CreateTime
		if !exists {
			v.CreateTime = v.UpdateTime
		}
		if err = validateCatalog(tx, v); err != nil {
			return err
		}
		if exists {
			if err = snapshotPolicy(tx, &current, "baseline", true); err != nil {
				return err
			}
			res := tx.Model(v).Where("revision=?", q.Revision).Select("*").Omit("id").Updates(v)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return revisionConflict()
			}
		} else if err = tx.Create(v).Error; err != nil {
			return err
		}
		if err = snapshotPolicy(tx, v, q.Reason, false); err != nil {
			return err
		}
		if haveDraft {
			res := tx.Where("id=? AND revision=?", q.Id, draft.Revision).Delete(&authing.PolicyDraft{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return revisionConflict()
			}
		}
		result = v
		return authing.RecordChange(tx, q.Operation+"_policy", fmt.Sprintf("%s/%d", q.Id, v.Revision))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func comparePolicies(a, b *auth.Policy) []string {
	fields := []string{}
	msg := a.ProtoReflect()
	desc := msg.Descriptor().Fields()
	for i := 0; i < desc.Len(); i++ {
		field := desc.Get(i)
		key := string(field.Name())
		switch key {
		case "id", "domain", "revision", "create_time", "update_time":
			continue
		}
		left, right := proto.Clone(a), proto.Clone(b)
		for j := 0; j < desc.Len(); j++ {
			if i != j {
				left.ProtoReflect().Clear(desc.Get(j))
				right.ProtoReflect().Clear(desc.Get(j))
			}
		}
		if !proto.Equal(left, right) {
			fields = append(fields, key)
		}
	}
	return fields
}

func (s *authingServer) InspectCatalog(ctx context.Context, in *pb.InspectCatalogRequest) (*auth.CatalogImpact, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	q := in.GetInput()
	if q == nil || !catalogID.MatchString(q.Id) || q.Domain == "" || !slices.Contains([]string{"policy", "role", "resource", "group"}, q.Kind) {
		return nil, bad("invalid catalog request")
	}
	out := &auth.CatalogImpact{}
	err = tx.Transaction(func(tx *gorm.DB) error {
		if q.Kind == "policy" {
			var history []authing.PolicyRevision
			if err := tx.Where("domain=? AND id=?", q.Domain, q.Id).Order("revision ASC").Find(&history).Error; err != nil {
				return err
			}
			for _, row := range history {
				p, err := loadPolicySnapshot(row.Snapshot, q.Domain, q.Id, row.Revision)
				if err != nil {
					return err
				}
				out.Revisions = append(out.Revisions, p)
			}
			var current auth.Policy
			if err := tx.Where("domain=? AND id=?", q.Domain, q.Id).Find(&current).Error; err != nil {
				return err
			}
			if current.Id != "" && (len(history) == 0 || history[len(history)-1].Revision < current.Revision) {
				out.Revisions = append(out.Revisions, &current)
			}
			var draft authing.PolicyDraft
			if err := tx.Where("domain=? AND id=?", q.Domain, q.Id).Find(&draft).Error; err != nil {
				return err
			}
			if draft.ID != "" {
				v, err := loadPolicySnapshot(draft.Snapshot, q.Domain, q.Id, draft.Revision)
				if err != nil {
					return err
				}
				out.Draft = v
			}
			if q.Revision != 0 || q.CompareRevision != 0 {
				var a, b *auth.Policy
				for _, p := range out.Revisions {
					if p.Revision == q.Revision {
						a = p
					}
					if p.Revision == q.CompareRevision {
						b = p
					}
				}
				if a == nil || b == nil {
					return revisionConflict()
				}
				out.ChangedFields = comparePolicies(a, b)
			}
		}
		refs, err := catalogReferences(tx, q.Domain, q.Kind, q.Id)
		if err != nil {
			return err
		}
		out.References = refs
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Both the preflight and deletion paths include live object references.
// Draft references also prevent deleting and later rebinding an identifier.
func catalogReferences(tx *gorm.DB, domain, kind, id string) ([]string, error) {
	var refs []string
	add := func(kind, id string) { refs = append(refs, kind+"/"+id) }
	var bindings []*auth.Binding
	if err := tx.Where("domain=?", domain).Find(&bindings).Error; err != nil {
		return nil, err
	}
	var roles []*auth.Role
	if err := tx.Where("domain=?", domain).Find(&roles).Error; err != nil {
		return nil, err
	}
	for _, b := range bindings {
		hits := kind == "role" && b.RoleId == id || kind == "resource" && b.Resource == id || kind == "group" && b.SubjectType == "group" && b.SubjectId == id
		if kind == "policy" {
			for _, role := range roles {
				if b.RoleId == role.Id && slices.Contains(role.PolicyIds, id) {
					hits = true
				}
			}
		}
		if hits {
			add("binding", b.Id)
		}
	}
	switch kind {
	case "policy":
		for _, role := range roles {
			if slices.Contains(role.PolicyIds, id) {
				add("role", role.Id)
			}
		}
	case "role":
		var ds []*auth.Delegation
		if err := tx.Where("domain=?", domain).Find(&ds).Error; err != nil {
			return nil, err
		}
		for _, d := range ds {
			if slices.Contains(d.RoleIds, id) {
				add("delegation", d.Id)
			}
		}
	case "group":
		var admissions []*auth.Admission
		if err := tx.Where("domain=? AND subject_type='group' AND subject_id=?", domain, id).Find(&admissions).Error; err != nil {
			return nil, err
		}
		for _, a := range admissions {
			add("admission", a.Id)
		}
	}
	if kind == "resource" || kind == "group" {
		check := func(label string, p *auth.Policy) {
			if kind == "resource" && slices.ContainsFunc(p.Permissions, func(v *auth.Permission) bool { return v.GetResource() == id }) || kind == "group" && slices.ContainsFunc(p.Subjects, func(v *auth.Subject) bool { return v.GetType() == "group" && v.GetId() == id }) {
				add(label, p.Id)
			}
		}
		var policies []*auth.Policy
		if err := tx.Where("domain=?", domain).Find(&policies).Error; err != nil {
			return nil, err
		}
		for _, p := range policies {
			check("policy", p)
		}
		var drafts []authing.PolicyDraft
		if err := tx.Where("domain=?", domain).Find(&drafts).Error; err != nil {
			return nil, err
		}
		for _, row := range drafts {
			p, err := loadPolicySnapshot(row.Snapshot, row.Domain, row.ID, row.Revision)
			if err != nil {
				return nil, err
			}
			check("draft", p)
		}
	}
	if kind == "policy" || kind == "resource" {
		var rows []authing.DataPolicyRecord
		if err := tx.Where("domain=?", domain).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if kind == "resource" && row.Resource == id {
				add("data_policy", row.ID)
			}
			if kind == "policy" {
				for _, body := range [][]byte{row.Draft, row.Published} {
					if len(body) == 0 {
						continue
					}
					var p auth.DataPolicyDraft
					if jsoniter.Unmarshal(body, &p) != nil {
						return nil, core.NewUnavailableError("invalid data policy")
					}
					for _, rule := range p.Rules {
						if rule.GetPolicyId() == id {
							add("data_policy", row.ID)
						}
					}
				}
			}
		}
	}
	slices.Sort(refs)
	return slices.Compact(refs), nil
}
