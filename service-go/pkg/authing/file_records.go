package authing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/fileaccess"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const recordService = "armory.file.v1.File"

// FileRecord is supplied by the application through the offline importer. The
// wire methods expose only a record ID and a version, never an object key or
// self-reported business attributes.
type FileRecord struct {
	PreviewRegion         *fileaccess.Region `json:"previewRegion,omitempty"`
	ID                    string             `json:"id"`
	Domain                string             `json:"domain"`
	Application           string             `json:"application"`
	Environment           string             `json:"environment"`
	CompanyID             string             `json:"companyId"`
	ProjectID             string             `json:"projectId"`
	ApplicableDisciplines []string           `json:"applicableDisciplines"`
	Version               int64              `json:"version"`
	ExpiresAt             time.Time          `json:"expiresAt"`
	Original              fileaccess.Object  `json:"original"`
	Preview               *fileaccess.Object `json:"preview,omitempty"`
	AllowDownload         bool               `json:"allowDownload"`
	Disabled              bool               `json:"disabled"`
}

// fileRecord holds the current business record reference, not its content.
// Withdrawals remain as tombstones so older exports cannot reactivate links.
type fileRecord struct {
	ID      string `gorm:"primaryKey;size:64"`
	Version int64
	Payload []byte
}

func (fileRecord) TableName() string { return "auth_file_records" }

func fileKey(domain, app, env, id string) string {
	return fingerprint(recordService, domain, app, env, id)
}

func (r FileRecord) valid() bool {
	if !(fileaccess.Target{RecordID: r.ID, Version: r.Version, Purpose: fileaccess.Preview}).Valid() ||
		r.Domain == "" || r.Application == "" || r.CompanyID == "" || r.Environment == "" {
		return false
	}
	if r.Disabled {
		return true
	}
	if !r.Original.Valid() || r.ProjectID == "" || r.ExpiresAt.IsZero() || len(r.ApplicableDisciplines) == 0 || len(r.ApplicableDisciplines) > 256 {
		return false
	}
	for _, value := range r.ApplicableDisciplines {
		if strings.TrimSpace(value) == "" || len(value) > 128 {
			return false
		}
	}
	if r.PreviewRegion != nil && (!r.PreviewRegion.Valid() || r.Preview == nil || r.Preview.MediaType != "image/png" || (r.Original.MediaType != "image/png" && r.Original.MediaType != "image/jpeg")) {
		return false
	}
	if r.Preview != nil {
		if !r.Preview.Valid() || r.Preview.SHA256 == r.Original.SHA256 {
			return false
		}
		switch r.Preview.MediaType {
		case "text/plain", "image/png", "image/jpeg":
		default:
			return false
		}
	}
	return r.Preview != nil || r.AllowDownload
}

var recordJSON = jsoniter.Config{DisallowUnknownFields: true}.Froze()

// SyncFileRecord must run in the same transaction as the trusted publication.
// Updates, withdrawals and replacements must all advance the version.
func SyncFileRecord(tx *gorm.DB, r FileRecord) error {
	invalid := core.NewInvalidArgumentError("invalid file record")
	if !r.valid() {
		return invalid
	}
	d, err := LoadDirectory(tx, r.Domain, true)
	if err != nil {
		return DBError(err)
	}
	app := d.App(r.Application, r.Environment)
	if app == nil || app.Service != recordService || !d.Company(r.CompanyID) {
		return invalid
	}
	raw, err := recordJSON.Marshal(r)
	if err != nil {
		return invalid
	}
	row := fileRecord{ID: fileKey(r.Domain, r.Application, r.Environment, r.ID), Version: r.Version, Payload: raw}
	if row.ID == "" {
		return invalid
	}
	var old fileRecord
	err = locked(tx).First(&old, "id=?", row.ID).Error
	conflict := core.NewAlreadyExistsError("file record changed")
	var write *gorm.DB
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		write = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	case err != nil:
		return DBError(err)
	default:
		var previous FileRecord
		if old.Version >= r.Version || recordJSON.Unmarshal(old.Payload, &previous) != nil || previous.CompanyID != r.CompanyID {
			return conflict
		}
		write = tx.Model(&old).Where("version=?", old.Version).Select("version", "payload").Updates(&row)
	}
	if write.Error != nil {
		return DBError(write.Error)
	}
	if write.RowsAffected != 1 {
		return conflict
	}
	reason := "published"
	if r.Disabled {
		reason = "withdrawn"
	}
	return record(tx, AuditEvent{Operation: "sync_file_record", Domain: r.Domain, CompanyID: r.CompanyID, Application: r.Application, Environment: r.Environment, TargetID: fmt.Sprintf("%s/%d", r.ID, r.Version), Reason: reason, Outcome: "success"})
}

// ImportFileRecords is an atomic, strict offline import. Unknown fact fields
// and unsupported versions must be reviewed before publication.
func ImportFileRecords(db *gorm.DB, data []byte) error {
	var snapshot struct {
		Contract string       `json:"contract"`
		Records  []FileRecord `json:"records"`
	}
	invalid := core.NewInvalidArgumentError("invalid file record snapshot")
	if len(data) > 4<<20 || recordJSON.Unmarshal(data, &snapshot) != nil || snapshot.Contract != fileaccess.Contract || len(snapshot.Records) == 0 || len(snapshot.Records) > 1000 {
		return invalid
	}
	return db.Transaction(func(tx *gorm.DB) error {
		seen := map[string]bool{}
		for _, r := range snapshot.Records {
			k := fileKey(r.Domain, r.Application, r.Environment, r.ID)
			if seen[k] {
				return invalid
			}
			seen[k] = true
			if err := SyncFileRecord(tx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

// ResolveFile returns one artifact for the verified employee. Both phases of
// delivery execute this exact same decision against the live database.
func (m *Manager) ResolveFile(ctx context.Context, target fileaccess.Target) (fileaccess.Decision, error) {
	return m.resolveFile(ctx, target, nil)
}

// ConfirmFile rechecks the pinned decision in the same transaction as the
// authorization audit. The transport must not release anything before commit.
func (m *Manager) ConfirmFile(ctx context.Context, pinned fileaccess.Decision) (fileaccess.Decision, error) {
	return m.resolveFile(ctx, pinned.Target, &pinned)
}

func (m *Manager) resolveFile(ctx context.Context, target fileaccess.Target, pinned *fileaccess.Decision) (fileaccess.Decision, error) {
	var result fileaccess.Decision
	if !target.Valid() {
		return result, scopeDenied()
	}
	err := m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		s := p.Session
		employee, app, jobs := d.Resolve(p.User, s.Scope)
		if len(jobs) == 0 || app.Service != recordService {
			return scopeDenied()
		}
		local := *m
		local.DB = tx
		rights := &actionSet{}
		decision, err := local.collectActions(ctx, p, "system:files."+s.Application, "read", d, rights)
		if err != nil {
			return err
		}
		if !decision.Allowed || !rights.has(target.Purpose) || target.Purpose == fileaccess.Download && !rights.has("export") {
			return scopeDenied()
		}
		var q Qualification
		err = tx.First(&q, "domain=? AND employee_id=? AND application=?", p.User.Domain, employee.Id, app.Id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return scopeDenied()
		}
		if err != nil {
			return DBError(err)
		}
		if q.CompanyID != s.CompanyID || q.Environment != s.Environment || q.Revision < 1 || !q.ExpiresAt.After(time.Now()) {
			return scopeDenied()
		}
		var row fileRecord
		key := fileKey(p.User.Domain, s.Application, s.Environment, target.RecordID)
		err = tx.First(&row, "id=? AND version=?", key, target.Version).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return scopeDenied()
		}
		if err != nil {
			return DBError(err)
		}
		var r FileRecord
		if recordJSON.Unmarshal(row.Payload, &r) != nil || !r.valid() || r.Disabled || r.ID != target.RecordID || r.Version != target.Version ||
			r.Domain != p.User.Domain || r.CompanyID != s.CompanyID || r.Application != s.Application || r.Environment != s.Environment ||
			!r.ExpiresAt.After(time.Now()) || !slices.Contains(q.ProjectIDs, r.ProjectID) || len(intersect(q.Disciplines, r.ApplicableDisciplines)) == 0 {
			return scopeDenied()
		}
		var obj fileaccess.Object
		switch target.Purpose {
		case fileaccess.Download:
			if !r.AllowDownload {
				return scopeDenied()
			}
			obj = r.Original
		case fileaccess.Preview:
			if r.Preview == nil {
				return scopeDenied()
			}
			obj = *r.Preview
		default:
			return scopeDenied()
		}
		slices.Sort(rights.revisions)
		rev := fingerprint(p.User.Id, s.ID, s.Scope, s.Version, jobs, rights.revisions, q, r, target)
		if rev == "" {
			return scopeDenied()
		}
		result = fileaccess.Decision{Contract: fileaccess.Contract, Target: target, Object: obj, Revision: rev}
		if target.Purpose == fileaccess.Preview && r.PreviewRegion != nil {
			result.Source = r.Original
			result.Region = *r.PreviewRegion
		}
		if pinned != nil {
			if result != *pinned {
				return core.NewAlreadyExistsError("file authorization changed")
			}
			return record(tx, deliveryAudit(result, "allowed", "file_verified"))
		}
		return nil
	})
	return result, err
}

func deliveryAudit(d fileaccess.Decision, outcome, reason string) AuditEvent {
	return AuditEvent{Operation: d.Target.Purpose + "_file", TargetID: fmt.Sprintf("%s/%d", d.Target.RecordID, d.Target.Version), PolicyVersion: d.Revision, Outcome: outcome, Reason: reason}
}

// RecordFileFailure accounts for failures in a bound HTTP writer, which runs
// after the endpoint middleware. Never log the object key or storage error.
func (m *Manager) RecordFileFailure(ctx context.Context, d fileaccess.Decision, failure error) error {
	return m.Transaction(ctx, func(tx *gorm.DB) error { return record(tx, deliveryAudit(d, "denied", credential.Reason(failure))) })
}
