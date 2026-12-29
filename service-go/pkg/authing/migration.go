package authing

import (
	"fmt"
	"slices"
	"sort"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PolicyBackup struct {
	ID       string `gorm:"primaryKey;size:191"`
	Original []byte
}

func (PolicyBackup) TableName() string { return "auth_policy_backup_s07" }

// ConvertConditions is an offline migration only. Reject unrecognized keys,
// types and aliases before writing any policy. Preserve the old string rules.
func ConvertConditions(tx *gorm.DB, apply bool) ([]string, error) {
	var report []string
	var policies []*auth.Policy
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Find(&policies).Error; err != nil {
		return nil, err
	}
	for _, old := range policies {
		p := proto.Clone(old).(*auth.Policy)
		changed := false
		for _, c := range p.Conditions {
			if c == nil {
				return report, fmt.Errorf("invalid condition in %s", p.Id)
			}
			if c.Operator != "in" && c.Operator != "not_in" {
				continue
			}
			if c.Negated || len(c.Values) == 0 {
				return report, fmt.Errorf("ambiguous legacy condition in %s", p.Id)
			}
			changed = true
			var before []string
			for _, v := range c.Values {
				if v == nil {
					return report, fmt.Errorf("null constant in %s", p.Id)
				}
				value, ok := v.ToInterface().(string)
				if !ok {
					return report, fmt.Errorf("non-string constant in %s", p.Id)
				}
				before = append(before, value)
			}
			negate := c.Operator == "not_in"
			c.Operator, c.Negated = "contains", negate
			sort.Slice(c.Values, func(i, j int) bool { return c.Values[i].ToInterface().(string) < c.Values[j].ToInterface().(string) })
			c.Values = slices.CompactFunc(c.Values, func(a, b *core.Value) bool { return a.ToInterface() == b.ToInterface() })
			miss := "__non_member__"
			for slices.Contains(before, miss) {
				miss += "_"
			}
			for _, fact := range append(before, miss) {
				if (slices.Contains(before, fact) != negate) != conditionMatches(c, fact) {
					return report, fmt.Errorf("truth table mismatch in %s", p.Id)
				}
			}
		}
		if err := ValidatePolicy(p); err != nil {
			return report, fmt.Errorf("policy %s requires manual review", p.Id)
		}
		if !changed {
			continue
		}
		report = append(report, p.Id)
		if !apply {
			continue
		}
		body, err := jsoniter.Marshal(old)
		if err != nil {
			return report, err
		}
		if err := tx.Create(&PolicyBackup{ID: p.Id, Original: body}).Error; err != nil {
			return report, err
		}
		p.Revision++
		if err := tx.Model(p).Select("conditions", "revision").Updates(p).Error; err != nil {
			return report, err
		}
		if err := RecordChange(tx, "convert_conditions", p.Id); err != nil {
			return report, err
		}
	}
	return report, nil
}

// Retiring a shared ID keeps historical references and prevents ordinary
// account administration from turning that identity back into a writer.
type RetiredIdentity struct {
	UserID string `gorm:"primaryKey;size:128"`
}

func (RetiredIdentity) TableName() string { return "auth_retired_identities" }

func RetireShared(tx *gorm.DB, id string) error {
	var u auth.User
	if id == "" {
		return fmt.Errorf("user ID required")
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ? AND is_admin = ?", id, false).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&RetiredIdentity{UserID: id}).Error; err != nil {
		return err
	}
	if err := tx.Model(&u).UpdateColumn("disabled", true).Error; err != nil {
		return err
	}
	if err := tx.Model(&auth.Delegation{}).Where("employee_id IN (?)", tx.Model(&auth.Employee{}).Select("id").Where("user_id = ?", id)).Update("disabled", true).Error; err != nil {
		return err
	}
	if err := RevokeUser(tx, id); err != nil {
		return err
	}
	return RecordChange(tx, "retire_shared", id)
}
