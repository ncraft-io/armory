package authing

import "github.com/ncraft-io/armory/go/pkg/armory/auth"

// DispatchState belongs to the source record. A nonempty lease identifies the
// only worker allowed to acknowledge an attempt. Due is also the lease expiry
// (Unix seconds). Defaults make pre-upgrade rows immediately eligible.
type DispatchState struct {
	DispatchDue      int64  `gorm:"not null;default:0;index"`
	DispatchLease    string `gorm:"size:64;not null;default:''"`
	DispatchAttempts int    `gorm:"not null;default:0"`
	DispatchError    string `gorm:"size:32;not null;default:''"`
}

// ReleasedClaim records only what a successor needs to re-check a claim.
// The original signature, conclusion and any subsequent owner stay private.
type ReleasedClaim struct {
	NoticeID string `gorm:"primaryKey;size:64" json:"-"`
	WorkID   string `gorm:"primaryKey;size:191" json:"workId"`
	Revision int64  `json:"revision"`
}

func (ReleasedClaim) TableName() string { return "auth_released_claims" }

// Entry is the same projection used by the audit viewer.
func (e AuditEvent) Entry() *auth.AuditEntry { return auditRow(e) }
