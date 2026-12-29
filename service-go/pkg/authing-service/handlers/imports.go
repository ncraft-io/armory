package handlers

import (
	"context"
	"strings"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/segmentio/ksuid"
	"gorm.io/gorm"
)

func (s *authingServer) PreviewUsers(ctx context.Context, in *pb.PreviewUsersRequest) (*auth.ImportReport, error) {
	return s.importBatch(ctx, in.GetInput(), false)
}
func (s *authingServer) ImportUsers(ctx context.Context, in *pb.ImportUsersRequest) (*auth.ImportReport, error) {
	return s.importBatch(ctx, in.GetInput(), true)
}

func (s *authingServer) importBatch(ctx context.Context, b *auth.ImportBatch, commit bool) (*auth.ImportReport, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	if b == nil || len(b.Rows) == 0 || len(b.Rows) > 100 {
		return nil, bad("expected 1 to 100 rows")
	}
	report := &auth.ImportReport{Count: int32(len(b.Rows))}
	err = tx.Transaction(func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, b.Domain, commit)
		if err != nil {
			return err
		}
		if !d.Enabled() {
			return bad("enabled identity domain required")
		}
		seen := map[string]bool{}
		for i, row := range b.Rows {
			conflict := func(field, why string) {
				report.Conflicts = append(report.Conflicts, &auth.ImportConflict{Row: int32(i + 1), Field: field, Reason: why})
			}
			u := row.GetUser()
			if u == nil {
				conflict("user", "required")
				continue
			}
			if u.Domain != "" && u.Domain != b.Domain {
				conflict("domain", "mismatch")
			}
			if strings.TrimSpace(u.Name) == "" || len(u.Name) > 128 {
				conflict("name", "invalid")
			}
			if len(u.Password) < 8 || len(u.Password) > 1024 {
				conflict("password", "invalid")
			}
			if len(u.EmailAddress) > 256 || len(u.PhoneNumber) > 64 || len(u.Id) > 128 {
				conflict("user", "invalid_length")
			}
			if serverFields(u) {
				conflict("user", "server_managed")
			}
			if row.CompanyId != "" && !d.Company(row.CompanyId) {
				conflict("companyId", "invalid")
			}
			for _, pair := range [][2]string{{"id", u.Id}, {"name", u.Name}, {"email", u.EmailAddress}, {"phone", u.PhoneNumber}, {"externalCode", row.ExternalCode}} {
				kind, value := pair[0], strings.TrimSpace(pair[1])
				if value == "" {
					continue
				}
				key := authing.IdentityID(b.Domain, kind, value)
				if kind == "externalCode" {
					key = row.CompanyId + "/" + key
				}
				if seen[key] {
					conflict(kind, "duplicate_in_batch")
					continue
				}
				seen[key] = true
				var count int64
				switch kind {
				case "id":
					if err := tx.Unscoped().Model(&auth.User{}).Where("id = ?", u.Id).Count(&count).Error; err != nil {
						return err
					}
					if count == 0 {
						if err := tx.Model(&authing.LoginIdentity{}).Where("id = ?", key).Count(&count).Error; err != nil {
							return err
						}
					}
				case "externalCode":
					if row.CompanyId == "" {
						conflict("companyId", "required")
					}
					for _, e := range d.Employees {
						if e.CompanyId == row.CompanyId && e.LeftTime == nil && strings.EqualFold(e.ExternalCode, value) {
							count++
						}
					}
				default:
					if err := tx.Model(&authing.LoginIdentity{}).Where("id = ?", key).Count(&count).Error; err != nil {
						return err
					}
				}
				if count > 0 {
					conflict(kind, "already_exists")
				}
			}
		}
		if !commit || len(report.Conflicts) > 0 {
			return nil
		}
		report.BatchId = ksuid.New().String()
		for _, row := range b.Rows {
			u, err := accountInput(row.User, b.Domain)
			if err != nil {
				return err
			}
			if err := authing.CreateAccount(tx, u); err != nil {
				return err
			}
			if row.CompanyId != "" {
				employee := &auth.Employee{Id: ksuid.New().String(), Domain: b.Domain, CompanyId: row.CompanyId, UserId: u.Id, ExternalCode: strings.TrimSpace(row.ExternalCode)}
				if err := tx.Create(employee).Error; err != nil {
					return err
				}
				if err := authing.RecordScopedChange(tx, "save_employee", employee.Id, authing.Scope{CompanyID: employee.CompanyId, EmployeeID: employee.Id}); err != nil {
					return err
				}
			}
		}
		if err := authing.SnapshotDirectory(tx, b.Domain, "import_users", report.BatchId, "", ""); err != nil {
			return err
		}
		return authing.RecordChange(tx, "import_users", report.BatchId)
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}
