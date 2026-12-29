package handlers

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	nserver "github.com/ncraft-io/ncraft/go/pkg/gokit/server"

	"github.com/segmentio/ksuid"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type authingServer struct {
	pb.UnimplementedAuthingServer
	manager *authing.Manager
}

func NewService() pb.AuthingServer                              { return &authingServer{} }
func NewServiceWithManager(m *authing.Manager) pb.AuthingServer { return &authingServer{manager: m} }
func (s *authingServer) security() (*authing.Manager, error) {
	if s.manager != nil {
		return s.manager, nil
	}
	return authing.Default()
}
func (s *authingServer) Start(nserver.Config) error { _, err := s.security(); return err }

func loadUser(tx *gorm.DB, id string, lock bool) (*auth.User, error) {
	if id == "" {
		return nil, core.NewInvalidArgumentError("user id required")
	}
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var u auth.User
	if err := tx.First(&u, "id = ?", id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("user not found")
	} else if err != nil {
		return nil, authing.DBError(err)
	}
	return &u, nil
}
func serverFields(input *auth.User) bool {
	return input.EmailVerified || input.PhoneVerified || input.IsAdmin || input.Active || input.Disabled || input.Locked || input.OtpSecret != "" || input.Salt != "" || input.PasswordAlgorithm != "" || input.SessionVersion != 0 || input.DeleteTime != nil || input.CreateTime != nil || input.UpdateTime != nil || input.LoginTime != nil
}
func accountInput(input *auth.User, domain string) (*auth.User, error) {
	if input == nil {
		return nil, core.NewInvalidArgumentError("user required")
	}
	if input.Domain != "" && input.Domain != domain {
		return nil, core.NewInvalidArgumentError("user domain differs from request")
	}
	if serverFields(input) {
		return nil, core.NewInvalidArgumentError("server-managed user fields cannot be supplied")
	}
	hashed, err := auth.HashPassword(input.Password)
	if err != nil {
		return nil, core.NewInvalidArgumentError("%s", err)
	}
	u := proto.Clone(input).(*auth.User)
	if u.Id == "" {
		u.Id = ksuid.New().String()
	}
	if len(u.Id) > 128 {
		return nil, core.NewInvalidArgumentError("user id too long")
	}
	u.Domain = domain
	u.Password = hashed
	u.PasswordAlgorithm = "argon2id"
	u.SessionVersion = 1
	u.CreateTime = core.Now()
	u.UpdateTime = core.Now()
	return u, nil
}
func (s *authingServer) CreateUser(ctx context.Context, in *pb.CreateUserRequest) (*auth.User, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	u, err := accountInput(in.User, in.Domain)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	err = m.Transaction(ctx, func(tx *gorm.DB) error { return authing.CreateAccount(tx, u) })
	if err != nil {
		return nil, err
	}
	return auth.PublicUser(u), nil
}
func (s *authingServer) BatchCreateUsers(ctx context.Context, in *pb.BatchCreateUsersRequest) (*pb.BatchCreateUsersResponse, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil || len(in.Users) == 0 || len(in.Users) > 100 {
		return nil, core.NewInvalidArgumentError("1 to 100 users required")
	}
	users := make([]*auth.User, 0, len(in.Users))
	for _, input := range in.Users {
		u, err := accountInput(input, in.Domain)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		for _, u := range users {
			if err := authing.CreateAccount(tx, u); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, u := range users {
		users[i] = auth.PublicUser(u)
	}
	return &pb.BatchCreateUsersResponse{Users: users}, nil
}
func (s *authingServer) UpdateUser(ctx context.Context, in *pb.UpdateUserRequest) (*core.Null, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.User == nil || in.Id == "" {
		return nil, core.NewInvalidArgumentError("user required")
	}
	if !p.User.IsAdmin && p.User.Id != in.Id {
		return nil, core.NewPermissionDeniedError("cannot update another user")
	}
	u := in.User
	if (u.Id != "" && u.Id != in.Id) || (u.Domain != "" && u.Domain != in.Domain) || u.EmailVerified || u.PhoneVerified || u.IsAdmin || u.Active || u.Disabled || u.Locked || u.Password != "" || u.Salt != "" || u.PasswordAlgorithm != "" || u.OtpSecret != "" || u.SessionVersion != 0 || u.DeleteTime != nil || u.CreateTime != nil || u.UpdateTime != nil || u.LoginTime != nil {
		return nil, core.NewInvalidArgumentError("only profile fields may be updated")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	err = authing.Mutate(m.DB.WithContext(ctx), "update_user", in.Id, func(tx *gorm.DB) error {
		old, err := loadUser(tx, in.Id, true)
		if err != nil {
			return err
		}
		if old.Domain != in.Domain {
			return core.NewNotFoundError("user not found in domain")
		}
		if u.Name != "" && u.Name != old.Name {
			return core.NewInvalidArgumentError("login name is immutable")
		}
		old.Description = u.Description
		old.NickName = u.NickName
		if old.PhoneNumber != u.PhoneNumber {
			if old.PhoneVerified {
				return core.NewPermissionDeniedError("phone replacement requires verification")
			}
			old.PhoneVerified = false
			if old.PhoneNumber != "" {
				if err := authing.Notify(tx, old.Id, "contact_changed", "phone", old.PhoneNumber); err != nil {
					return err
				}
			}
		}
		if old.EmailAddress != u.EmailAddress {
			old.EmailVerified = false
			if old.EmailAddress != "" {
				if err := authing.Notify(tx, old.Id, "contact_changed", "email", old.EmailAddress); err != nil {
					return err
				}
			}
		}
		old.PhoneNumber = u.PhoneNumber
		old.EmailAddress = u.EmailAddress
		if len(old.EmailAddress) > 256 || len(old.PhoneNumber) > 64 {
			return core.NewInvalidArgumentError("invalid contact information")
		}
		if err := authing.SyncIdentities(tx, old); err != nil {
			return err
		}
		return tx.Model(&auth.User{}).Where("id = ?", in.Id).Updates(map[string]interface{}{"email_verified": old.EmailVerified, "phone_verified": old.PhoneVerified, "description": u.Description, "nick_name": u.NickName, "phone_number": u.PhoneNumber, "email_address": u.EmailAddress, "update_time": core.Now()}).Error
	})
	return &core.Null{}, err
}
func (s *authingServer) ActivateAccount(ctx context.Context, request *pb.ActivateAccountRequest) (*auth.LogonUser, error) {
	in := request.GetInput()
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || in.UserId != p.User.Id || in.Domain != p.User.Domain || p.Session.Purpose != "activation" {
		return nil, core.NewPermissionDeniedError("matching activation session required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ActivateLegacy(ctx, p, in)
}
func (s *authingServer) DeleteUser(ctx context.Context, in *pb.DeleteUserRequest) (*core.Null, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	err = authing.Mutate(m.DB.WithContext(ctx), "delete_user", in.Id, func(tx *gorm.DB) error {
		u, err := loadUser(tx, in.Id, true)
		if err != nil {
			return err
		}
		if u.IsAdmin {
			return core.NewPermissionDeniedError("platform administrators cannot be deleted through this API")
		}
		if err = authing.RevokeUser(tx, u.Id); err != nil {
			return err
		}
		if err = tx.Where("subject_type = ? AND subject_id = ?", "user", u.Id).Delete(&auth.Binding{}).Error; err != nil {
			return err
		}
		var groups []*auth.Group
		if err = tx.Where("domain = ?", u.Domain).Find(&groups).Error; err != nil {
			return err
		}
		for _, g := range groups {
			ids := auth.GroupUserIds{}
			for _, id := range g.UserIds {
				if id != u.Id {
					ids = append(ids, id)
				}
			}
			g.UserIds = ids
			if err = tx.Model(g).Select("user_ids").Updates(g).Error; err != nil {
				return err
			}
		}
		if err = tx.Where("user_id = ?", u.Id).Delete(&authing.LoginIdentity{}).Error; err != nil {
			return err
		}
		if err = tx.Where("user_id = ?", u.Id).Delete(&authing.LoginAttempt{}).Error; err != nil {
			return err
		}
		var employees []*auth.Employee
		if err := tx.Where("user_id = ? AND left_time IS NULL", u.Id).Find(&employees).Error; err != nil {
			return err
		}
		for _, e := range employees {
			if err := authing.EndEmployment(tx, e); err != nil {
				return err
			}
		}
		return tx.Delete(u).Error
	})
	return &core.Null{}, err
}
func (s *authingServer) ChangePassword(ctx context.Context, request *pb.ChangePasswordRequest) (*core.Null, error) {
	in := request.GetInput()
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	self := p.User.Id == in.UserId
	if !self {
		return nil, core.NewPermissionDeniedError("recovery approval required")
	}
	password, err := auth.HashPassword(in.NewPassword)
	if err != nil {
		return nil, core.NewInvalidArgumentError("%s", err)
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	err = authing.Mutate(m.DB.WithContext(ctx), "change_password", in.UserId, func(tx *gorm.DB) error {
		if err := m.CheckPasswordChange(tx, p); err != nil {
			return err
		}
		u, err := loadUser(tx, in.UserId, true)
		if err != nil {
			return err
		}
		if u.Domain != in.Domain {
			return core.NewNotFoundError("user not found in domain")
		}
		if !u.CheckPassword(in.OldPassword) {
			return core.NewPermissionDeniedError("invalid old password")
		}
		if err = tx.Model(&auth.User{}).Where("id = ?", u.Id).Updates(map[string]interface{}{"password": password, "password_algorithm": "argon2id", "salt": "", "update_time": core.Now()}).Error; err != nil {
			return err
		}
		return authing.RevokeUser(tx, u.Id)
	})
	return &core.Null{}, err
}
func (s *authingServer) SignIn(ctx context.Context, request *pb.SignInRequest) (*auth.LogonUser, error) {
	in := request.GetInput()
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Login(ctx, in.Domain, in.User, in.Type, in.Password, in.Otp)
}
func (s *authingServer) Logout(ctx context.Context, in *pb.LogoutRequest) (*core.Null, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil || (in.User != "" && in.User != p.User.Id) {
		return nil, core.NewInvalidArgumentError("logout user differs from session")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return &core.Null{}, authing.Mutate(m.DB.WithContext(ctx), "logout", p.User.Id, func(tx *gorm.DB) error { return tx.Delete(&authing.Session{}, "id = ?", p.Session.ID).Error })
}
func (s *authingServer) GetUser(ctx context.Context, in *pb.GetUserRequest) (*auth.User, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	if !p.User.IsAdmin && in.Id != p.User.Id {
		return nil, core.NewPermissionDeniedError("cannot read another user")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	u, err := loadUser(m.DB.WithContext(ctx), in.Id, false)
	return auth.PublicUser(u), err
}
func (s *authingServer) ListUser(ctx context.Context, in *pb.ListUserRequest) (*pb.ListUserResponse, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	var users []*auth.User
	total, next, err := listPage(m.DB.WithContext(ctx).Model(&auth.User{}).Where("domain = ?", in.Domain), in, &users)
	if err != nil {
		return nil, err
	}
	for i, u := range users {
		users[i] = auth.PublicUser(u)
	}
	return &pb.ListUserResponse{Users: users, TotalCount: total, NextPageToken: next}, nil
}
func (s *authingServer) SetUserStatus(ctx context.Context, in *pb.SetUserStatusRequest) (*auth.User, error) {
	if _, err := authing.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	var u *auth.User
	err = authing.Mutate(m.DB.WithContext(ctx), "set_user_status", in.Id, func(tx *gorm.DB) error {
		var err error
		u, err = loadUser(tx, in.Id, true)
		if err != nil {
			return err
		}
		if u.IsAdmin {
			return core.NewPermissionDeniedError("platform administrator status is managed offline")
		}
		if !in.Disabled {
			var n int64
			if err := tx.Model(&authing.RetiredIdentity{}).Where("user_id = ?", u.Id).Count(&n).Error; err != nil {
				return err
			}
			if n != 0 {
				return forbidden()
			}
		}
		if in.Disabled || in.Locked {
			if err := tx.Model(&auth.Delegation{}).Where("employee_id IN (?)", tx.Model(&auth.Employee{}).Select("id").Where("user_id = ?", u.Id)).Update("disabled", true).Error; err != nil {
				return err
			}
		}
		if err = tx.Model(u).Updates(map[string]interface{}{"disabled": in.Disabled, "locked": in.Locked, "update_time": core.Now()}).Error; err != nil {
			return err
		}
		if err = tx.Where("user_id = ?", u.Id).Delete(&authing.LoginAttempt{}).Error; err != nil {
			return err
		}
		return authing.RevokeUser(tx, u.Id)
	})
	if err != nil {
		return nil, err
	}
	u.Disabled = in.Disabled
	u.Locked = in.Locked
	return auth.PublicUser(u), nil
}
func (s *authingServer) RefreshSession(ctx context.Context, in *pb.RefreshSessionRequest) (*auth.LogonUser, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	var result *auth.LogonUser
	err = authing.Mutate(m.DB.WithContext(ctx), "refresh_session", p.User.Id, func(tx *gorm.DB) error {
		u, err := loadUser(tx, p.User.Id, true)
		if err != nil {
			return err
		}
		if u.Disabled || u.Locked || !u.Active || u.SessionVersion != p.Session.Version {
			return core.NewUnauthenticatedError("invalid session")
		}
		deleted := tx.Delete(&authing.Session{}, "id = ? AND expires_at > ?", p.Session.ID, time.Now())
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected != 1 {
			return core.NewUnauthenticatedError("session already rotated")
		}
		result, err = m.IssueSession(tx, u, "access", p.Session.Scope, p.Session.Proof, "")
		return err
	})
	return result, err
}
func (s *authingServer) GetCurrentUser(ctx context.Context, in *pb.GetCurrentUserRequest) (*auth.User, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	return auth.PublicUser(p.User), nil
}
func (s *authingServer) CheckAccess(ctx context.Context, in *pb.CheckAccessRequest) (*auth.AccessDecision, error) {
	if in == nil {
		return nil, core.NewInvalidArgumentError("request required")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Decide(ctx, in.Resource, in.Action)
}

type pageRequest interface {
	GetPageSize() int32
	GetPageToken() string
	GetSkip() int32
	GetFilter() string
	GetOrder() *core.Ordering
	GetFieldMask() *core.FieldMask
	GetUnique() bool
}

func listPage(tx *gorm.DB, in pageRequest, out interface{}) (int32, string, error) {
	if in.GetFilter() != "" || in.GetOrder() != nil || in.GetFieldMask() != nil || in.GetUnique() {
		return 0, "", core.NewInvalidArgumentError("auth lists support domain and pagination only")
	}
	size := int64(in.GetPageSize())
	if size == 0 {
		size = 100
	}
	if size < 1 || size > 500 || in.GetSkip() < 0 {
		return 0, "", core.NewInvalidArgumentError("invalid pagination")
	}
	page := int64(0)
	var err error
	if in.GetPageToken() != "" {
		page, err = strconv.ParseInt(in.GetPageToken(), 10, 32)
		if err != nil || page < 0 {
			return 0, "", core.NewInvalidArgumentError("invalid page token")
		}
	}
	offset := page*size + int64(in.GetSkip())
	if offset > 2147483647 {
		return 0, "", core.NewInvalidArgumentError("page offset too large")
	}
	var total int64
	if err = tx.Count(&total).Error; err != nil {
		return 0, "", authing.DBError(err)
	}
	if err = tx.Order("id").Offset(int(offset)).Limit(int(size)).Find(out).Error; err != nil {
		return 0, "", authing.DBError(err)
	}
	next := ""
	if offset+size < total {
		next = strconv.FormatInt(page+1, 10)
	}
	return int32(total), next, nil
}
