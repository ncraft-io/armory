package handlers

import (
	"context"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

func (s *authingServer) BeginAuthentication(ctx context.Context, in *pb.BeginAuthenticationRequest) (*auth.AuthenticationStep, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Begin(ctx, in.GetInput(), false)
}
func (s *authingServer) VerifyAuthentication(ctx context.Context, in *pb.VerifyAuthenticationRequest) (*auth.AuthenticationStep, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.VerifyStep(ctx, in.GetInput(), false)
}
func (s *authingServer) CompleteAuthentication(ctx context.Context, in *pb.CompleteAuthenticationRequest) (*auth.LogonUser, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Complete(ctx, in.GetInput(), false)
}
func (s *authingServer) CancelAuthentication(ctx context.Context, in *pb.CancelAuthenticationRequest) (*core.Null, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return &core.Null{}, m.Cancel(ctx, in.GetInput().GetFlowId())
}
func (s *authingServer) GetMySessions(ctx context.Context, _ *pb.GetMySessionsRequest) (*auth.SessionDirectory, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	var sessions []authing.Session
	tx := m.DB.WithContext(ctx)
	if err := tx.Where("user_id = ? AND version = ? AND purpose = ? AND expires_at > ? AND policy_version = ?", p.User.Id, p.User.SessionVersion, "access", time.Now(), p.Session.PolicyVersion).Order("created_at DESC").Find(&sessions).Error; err != nil {
		return nil, err
	}
	d, err := authing.LoadDirectory(tx, p.User.Domain, false)
	if err != nil {
		return nil, err
	}
	result := &auth.SessionDirectory{}
	for _, session := range sessions {
		if session.Application != "" {
			if _, _, jobs := d.Resolve(p.User, session.Scope); len(jobs) == 0 {
				continue
			}
		}
		result.Sessions = append(result.Sessions, session.Info(p.Session.ID))
	}
	return result, nil
}
func (s *authingServer) RevokeSession(ctx context.Context, in *pb.RevokeSessionRequest) (*core.Null, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	v := in.GetInput()
	if v == nil || v.All == (v.SessionId != "") {
		return nil, bad("select one session or all")
	}
	err = authing.Mutate(m.DB.WithContext(ctx), "revoke_session", p.User.Id, func(tx *gorm.DB) error {
		if v.All {
			return authing.RevokeSessions(tx, p.User.Id)
		}
		result := tx.Where("id = ? AND user_id = ?", v.SessionId, p.User.Id).Delete(&authing.Session{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return forbidden()
		}
		return nil
	})
	return &core.Null{}, err
}

// A switch never changes deployment or reuses the old credential.
func (s *authingServer) SwitchCompany(ctx context.Context, in *pb.SwitchCompanyRequest) (*auth.LogonUser, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	v := in.GetInput()
	if v == nil || p.Session.Application == "" || p.Session.Application != v.Application || p.Session.Environment != v.Environment {
		return nil, forbidden()
	}
	var out *auth.LogonUser
	err = authing.Mutate(m.DB.WithContext(ctx), "switch_company", v.EmployeeId, func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, p.User.Domain, true)
		if err != nil {
			return err
		}
		u, err := loadUser(tx, p.User.Id, true)
		if err != nil {
			return err
		}
		e := authing.FindID(d.Employees, v.EmployeeId)
		if u.SessionVersion != p.Session.Version || e == nil || e.UserId != u.Id || e.CompanyId == p.Session.CompanyID {
			return forbidden()
		}
		scope := p.Session.Scope
		scope.EmployeeID, scope.CompanyID = e.Id, e.CompanyId
		old := tx.Where("id = ? AND expires_at > ?", p.Session.ID, time.Now()).Delete(&authing.Session{})
		if old.Error != nil {
			return old.Error
		}
		if old.RowsAffected != 1 {
			return forbidden()
		}
		out, err = m.IssueSession(tx, u, "access", scope, p.Session.Proof, "")
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *authingServer) GetMyNotices(ctx context.Context, _ *pb.GetMyNoticesRequest) (*auth.SecurityInbox, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Inbox(ctx)
}

func (s *authingServer) ReadMyNotice(ctx context.Context, in *pb.ReadMyNoticeRequest) (*core.Null, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return &core.Null{}, m.ReadNotice(ctx, in.GetInput().GetId())
}
