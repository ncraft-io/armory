package handlers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// This application owns workflow state. Never accept an actor or signature
// supplied in the request. Recheck the scope and policy inside the write.
func (s *authingServer) work(ctx context.Context, action string, in *auth.WorkItemInput) (*auth.WorkItem, error) {
	if in == nil || !catalogID.MatchString(in.ItemId) {
		return nil, bad("work item id required")
	}
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	session := p.Session
	if session.EmployeeID == "" || session.Service != "armory.auth.v1.Authing" {
		return nil, forbidden()
	}
	var item auth.WorkItem
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, p.User.Domain, true)
		if err != nil {
			return err
		}
		u, err := loadUser(tx, p.User.Id, true)
		if err != nil {
			return err
		}
		if u.Disabled || !u.Active || u.Locked || u.SessionVersion != session.Version {
			return forbidden()
		}
		if _, _, jobs := d.Resolve(u, session.Scope); len(jobs) == 0 {
			return forbidden()
		}
		var current authing.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ? AND expires_at > ?", session.ID, time.Now()).Error; err != nil {
			return forbidden()
		}
		if current.Scope != session.Scope || current.UserID != u.Id {
			return forbidden()
		}
		local := *m
		local.DB = tx
		if err := local.Require(ctx, "system:workbench", action); err != nil {
			return err
		}
		if action == "open" {
			if strings.TrimSpace(in.Title) == "" || len(in.Title) > 256 || in.Revision != 0 {
				return bad("invalid title or revision")
			}
			item = auth.WorkItem{Id: in.ItemId, Title: in.Title, Domain: u.Domain, CompanyId: session.CompanyID, Application: session.Application, Environment: session.Environment, State: "open", Revision: 1}
			create := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
			if create.Error != nil {
				return create.Error
			}
			if create.RowsAffected != 1 {
				return core.NewAlreadyExistsError("work item exists")
			}
		} else {
			err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND domain = ? AND company_id = ? AND application = ? AND environment = ?", in.ItemId, u.Domain, session.CompanyID, session.Application, session.Environment).First(&item).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return forbidden()
			}
			if err != nil {
				return err
			}
			if action == "get" {
				return nil
			}
			if item.Revision != in.Revision || item.State == "submitted" {
				return core.NewAlreadyExistsError("stale work item")
			}
			oldState := item.State
			switch action {
			case "claim":
				if item.State != "open" {
					return core.NewAlreadyExistsError("item already claimed")
				}
				item.State, item.EmployeeId, item.UserId = "claimed", session.EmployeeID, u.Id
			case "release":
				if item.State != "claimed" {
					return core.NewAlreadyExistsError("not claimed")
				}
				item.State, item.EmployeeId, item.UserId = "open", "", ""
			case "submit":
				if item.State != "claimed" || item.EmployeeId != session.EmployeeID || item.UserId != u.Id {
					return forbidden()
				}
				if strings.TrimSpace(in.Conclusion) == "" || len(in.Conclusion) > 32768 {
					return bad("invalid conclusion")
				}
				item.State, item.Signature, item.Conclusion, item.SubmitTime = "submitted", u.Name, in.Conclusion, core.Now()
			default:
				return forbidden()
			}
			item.Revision++
			update := tx.Model(&item).Where("revision = ? AND state = ?", in.Revision, oldState).Select("state", "revision", "employee_id", "user_id", "signature", "conclusion", "submit_time").Updates(&item)
			if update.Error != nil {
				return update.Error
			}
			if update.RowsAffected != 1 {
				return core.NewAlreadyExistsError("work item changed")
			}
		}
		return authing.RecordChange(tx, action+"_work_item", item.Id)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *authingServer) OpenWorkItem(ctx context.Context, in *pb.OpenWorkItemRequest) (*auth.WorkItem, error) {
	return s.work(ctx, "open", in.GetInput())
}

func (s *authingServer) GetWorkItem(ctx context.Context, in *pb.GetWorkItemRequest) (*auth.WorkItem, error) {
	return s.work(ctx, "get", in.GetInput())
}

func (s *authingServer) ClaimWorkItem(ctx context.Context, in *pb.ClaimWorkItemRequest) (*auth.WorkItem, error) {
	return s.work(ctx, "claim", in.GetInput())
}

func (s *authingServer) ReleaseWorkItem(ctx context.Context, in *pb.ReleaseWorkItemRequest) (*auth.WorkItem, error) {
	return s.work(ctx, "release", in.GetInput())
}

func (s *authingServer) SubmitWorkItem(ctx context.Context, in *pb.SubmitWorkItemRequest) (*auth.WorkItem, error) {
	return s.work(ctx, "submit", in.GetInput())
}
