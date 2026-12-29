package hook

import (
	"context"
	"errors"
	"slices"

	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/logs"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type SQLRunner struct {
	SQL string
}

var errUnscoped = errors.New("unscoped hook disabled")

// A legacy hook has no declared dependencies. It can only run on a legacy
// deployment. Even a draft or a disabled policy closes the path permanently.
// Reserve the authority before checking, including on periodic timer ticks.
func (r *SQLRunner) run(ctx context.Context, cfg *Config, m *authing.Manager) error {
	if r == nil || r.SQL == "" || cfg == nil || !cfg.Enable || !slices.Contains(cfg.Sqls, r.SQL) || m == nil || m.DB == nil || m.DB.Dialector.Name() != "sqlite" {
		return errUnscoped
	}
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE auth_data_policies SET version=version WHERE 0").Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&authing.DataPolicyRecord{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errUnscoped
		}
		db := synchro.GetDataDB("")
		if db == nil || db.DB == nil {
			return errUnscoped
		}
		data, err := db.DB.DB()
		if err != nil {
			return err
		}
		authority, err := m.DB.DB()
		if err != nil {
			return err
		}
		if data == authority {
			return errUnscoped
		}
		return db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}).Exec(r.SQL).Error
	})
}

func (r *SQLRunner) Run(ctx context.Context) {
	m, err := authing.Default()
	if err != nil || r.run(ctx, GetHook().Config, m) != nil {
		logs.ErrLogw("legacy SQL hook unavailable")
	}
}
