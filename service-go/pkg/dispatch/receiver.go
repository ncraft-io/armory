package dispatch

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	jsoniter "github.com/json-iterator/go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Commit is stored in the receiving application's database alongside the
// business mutation, never in the sender's database. Retain for all replays.
type Commit struct {
	Key    string `gorm:"primaryKey;size:255"`
	Digest string `gorm:"size:64;not null"`
}

func (Commit) TableName() string { return "iam_delivery_commits" }

// Receiver binds a single trusted deployment or channel. The caller migrates
// Commit and provides its own transactional business operation. apply must
// return an error unless it durably archives the audit, enqueues the notice,
// or applies the handoff (including any requested legacy reconciliation).
func Receiver(db *gorm.DB, route Route, secret string, apply func(*gorm.DB, Message) error) (http.Handler, error) {
	if db == nil || !route.valid() || secret == "" || apply == nil {
		return nil, badRoute
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		var msg Message
		if err != nil || strict.Unmarshal(raw, &msg) != nil || msg.Route != route || msg.ID == "" || msg.Key() != r.Header.Get("Idempotency-Key") || !msg.valid() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		hash := sha256.Sum256(raw)
		commit := Commit{Key: msg.Key(), Digest: hex.EncodeToString(hash[:])}
		err = db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&commit)
			if insert.Error != nil {
				return insert.Error
			}
			if insert.RowsAffected == 1 {
				return apply(tx, msg)
			}
			var previous Commit
			if err := tx.Where(&Commit{Key: commit.Key}).First(&previous).Error; err != nil {
				return err
			}
			if previous.Digest != commit.Digest {
				return errors.New("conflicting redelivery")
			}
			return nil
		})
		if err != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = jsoniter.NewEncoder(w).Encode(Receipt{Key: commit.Key, Committed: true})
	}), nil
}

func (m Message) valid() bool {
	switch m.Channel {
	case "audit":
		return m.Audit != nil && m.Audit.Id == m.ID
	case "application":
		if m.ChangeID == "" || m.EmployeeID == "" || (m.Kind != "company_exit" && m.Kind != "transfer") {
			return false
		}
		if m.Reconcile {
			return m.ReleaseCount > 0 && len(m.Released) == 0
		}
		if int64(len(m.Released)) != m.ReleaseCount {
			return false
		}
		seen := map[string]bool{}
		for _, item := range m.Released {
			if item.WorkID == "" || item.Revision < 1 || seen[item.WorkID] {
				return false
			}
			seen[item.WorkID] = true
		}
		return true
	case "email", "phone", "operator":
		return m.UserID != "" && m.Destination != "" && m.Kind != ""
	}
	return false
}
