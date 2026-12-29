package authing

import (
	"context"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/gorm"
)

// BindRevisionCheck is for the trusted Unitable adapter only. It captures a
// reference to a live session, not its bearer, the request context or a cached
// permission. A worker cannot substitute a different deployment or account.
func (m *Manager) BindRevisionCheck(ctx context.Context, resource string) (func(context.Context) (*scope.Plan, error), error) {
	if m == nil || !dataResource.MatchString(resource) {
		return nil, scopeDenied()
	}
	actor, err := Current(ctx)
	if err != nil {
		return nil, err
	}
	owner := Principal{User: &auth.User{Id: actor.User.Id, Domain: actor.User.Domain, IsAdmin: actor.User.IsAdmin},
		Session: Session{ID: actor.Session.ID, Version: actor.Session.Version, Purpose: actor.Session.Purpose, Scope: actor.Session.Scope}}
	expires := time.Now().Add(2 * time.Minute)
	check := func(ctx context.Context) (*scope.Plan, error) {
		if !time.Now().Before(expires) {
			return nil, scopeDenied()
		}
		var plan *scope.Plan
		err := m.Transaction(ctx, func(tx *gorm.DB) error {
			d, err := LoadDirectory(tx, owner.User.Domain, true)
			if err != nil {
				return err
			}
			if !d.Enabled() {
				return scopeDenied()
			}
			user, err := m.confirmSession(tx, &owner)
			if err != nil {
				return err
			}
			var record DataPolicyRecord
			if err := tx.First(&record, "resource=? AND enabled=?", resource, true).Error; err != nil {
				return requiredRow(err)
			}
			draft, err := record.snapshot(record.Published)
			if err != nil {
				return err
			}
			plan, err = m.compileData(ctx, tx, d, &Principal{User: user, Session: owner.Session}, draft, record.Version, false, "row.hook")
			return err
		})
		if err != nil {
			if core.AsError(err) != nil {
				return nil, err
			}
			return nil, DBError(err)
		}
		return plan, nil
	}
	initial, err := check(ctx)
	if err != nil {
		return nil, err
	}
	digest := initial.Digest()
	return func(ctx context.Context) (*scope.Plan, error) {
		current, err := check(ctx)
		if err != nil {
			return nil, err
		}
		if current.Digest() != digest {
			return nil, staleScope()
		}
		return current, nil
	}, nil
}
