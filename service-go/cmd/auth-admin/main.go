// auth-admin is an offline administrative tool. It never starts a public server.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/dispatch"
	"github.com/ncraft-io/armory/service-go/pkg/model"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/config"
	"github.com/segmentio/ksuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func run() error {
	command := flag.String("command", "", "migrate, bootstrap-admin, migrate-passwords, reset-password, verify-contact, check-conditions, migrate-conditions, retire-shared, notify-agent-expiry, deliver, delivery-metrics, delivery-status, retry-delivery, sync-qualifications, sync-file-records")
	configFile := flag.String("config", "", "configuration file containing db")
	name := flag.String("name", "", "bootstrap login name")
	domain := flag.String("domain", "", "bootstrap domain")
	userID := flag.String("user-id", "", "account for offline password recovery")
	passwordFile := flag.String("password-file", "", "file containing the client credential (never pass a password on argv)")
	contact := flag.String("contact-kind", "", "email or phone, after independent verification")
	contactFile := flag.String("contact-file", "", "file containing the verified contact")
	qualificationFile := flag.String("qualification-file", "", "application-owned JSON qualification snapshot")
	fileRecords := flag.String("file-records", "", "application-owned versioned file record snapshot")
	routes := flag.String("routes", "", "JSON delivery routes with token environment variable names")
	limit := flag.Int("limit", 100, "maximum records per queue in one delivery pass")
	queue := flag.String("queue", "", "audit, notice, departure")
	deliveryID := flag.String("delivery-id", "", "single failed delivery to requeue")
	flag.Parse()
	if *configFile == "" {
		return fmt.Errorf("--config is required")
	}
	if err := config.LoadFile(*configFile); err != nil {
		return err
	}
	database := model.GetDB()
	if *command == "migrate" {
		return authing.Migrate(database)
	}
	tx := database.WithContext(credential.WithRequestID(context.Background())).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	switch *command {
	case "delivery-metrics":
		return dispatch.Metrics(tx, os.Stdout)
	case "delivery-status":
		state, err := dispatch.Inspect(tx)
		if err != nil {
			return err
		}
		return jsoniter.NewEncoder(os.Stdout).Encode(state)
	case "retry-delivery":
		return dispatch.Retry(tx, *queue, *deliveryID)
	case "deliver":
		raw, err := os.ReadFile(*routes)
		if err != nil {
			return err
		}
		worker, err := dispatch.New(raw)
		if err != nil {
			return err
		}
		result, err := worker.Run(tx, *limit)
		if err != nil {
			return err
		}
		if err := jsoniter.NewEncoder(os.Stdout).Encode(result); err != nil {
			return err
		}
		if result.Failed > 0 || result.LostLease > 0 {
			return fmt.Errorf("delivery incomplete; inspect delivery-status")
		}
		return nil
	case "sync-file-records":
		raw, err := os.ReadFile(*fileRecords)
		if err != nil {
			return err
		}
		return authing.ImportFileRecords(tx, raw)
	case "sync-qualifications":
		raw, err := os.ReadFile(*qualificationFile)
		if err != nil {
			return err
		}
		var rows []authing.Qualification
		codec := jsoniter.Config{DisallowUnknownFields: true}.Froze()
		if len(raw) > 4<<20 || codec.Unmarshal(raw, &rows) != nil || len(rows) == 0 || len(rows) > 1000 {
			return fmt.Errorf("invalid qualification snapshot")
		}
		return tx.Transaction(func(tx *gorm.DB) error {
			for _, q := range rows {
				if err := authing.SyncQualification(tx, q); err != nil {
					return err
				}
			}
			return nil
		})
	case "notify-agent-expiry":
		return tx.Transaction(func(tx *gorm.DB) error { return authing.EnqueueAgentExpiry(tx, time.Now()) })
	case "check-conditions", "migrate-conditions":
		var report []string
		err := tx.Transaction(func(tx *gorm.DB) error {
			var err error
			report, err = authing.ConvertConditions(tx, *command == "migrate-conditions")
			return err
		})
		if err != nil {
			return err
		}
		for _, id := range report {
			fmt.Println(*command, id)
		}
		return nil
	case "retire-shared":
		return tx.Transaction(func(tx *gorm.DB) error {
			return authing.RetireShared(tx, *userID)
		})
	case "verify-contact":
		expected, err := os.ReadFile(*contactFile)
		if err != nil {
			return err
		}
		return tx.Transaction(func(tx *gorm.DB) error {
			return authing.VerifyContact(tx, *userID, *contact, strings.TrimRight(string(expected), "\r\n"))
		})
	case "bootstrap-admin", "reset-password":
		if *passwordFile == "" {
			return fmt.Errorf("--password-file is required")
		}
		b, err := os.ReadFile(*passwordFile)
		if err != nil {
			return err
		}
		password, err := auth.HashPassword(strings.TrimRight(string(b), "\r\n"))
		if err != nil {
			return err
		}
		return tx.Transaction(func(tx *gorm.DB) error {
			if *command == "reset-password" {
				if *userID == "" {
					return fmt.Errorf("--user-id required")
				}
				var u auth.User
				if err := tx.First(&u, "id = ?", *userID).Error; err != nil {
					return err
				}
				if err := tx.Model(&u).Updates(map[string]interface{}{"password": password, "password_algorithm": "argon2id", "salt": "", "otp_secret": "", "active": false, "update_time": core.Now()}).Error; err != nil {
					return err
				}
				if err := tx.Where("user_id = ?", u.Id).Delete(&authing.LoginAttempt{}).Error; err != nil {
					return err
				}
				if err := authing.RevokeUser(tx, u.Id); err != nil {
					return err
				}
				if err := tx.Save(&authing.Recovery{UserID: u.Id}).Error; err != nil {
					return err
				}
				if err := authing.ActivationNotice(tx, &u); err != nil {
					return err
				}
				return authing.RecordChange(tx, "reset_password", u.Id)
			}
			if *name == "" {
				return fmt.Errorf("--name required")
			}
			u := &auth.User{Id: ksuid.New().String(), Name: *name, Domain: *domain, Password: password, PasswordAlgorithm: "argon2id", IsAdmin: true, SessionVersion: 1, CreateTime: core.Now(), UpdateTime: core.Now()}
			return authing.BootstrapAdmin(tx, u)
		})
	case "migrate-passwords":
		return tx.Transaction(func(tx *gorm.DB) error {
			var users []*auth.User
			if err := tx.Find(&users).Error; err != nil {
				return err
			}
			for _, u := range users {
				if u.PasswordAlgorithm == "argon2id" {
					continue
				}
				credential, err := u.LegacyCredential()
				if err != nil {
					return fmt.Errorf("legacy credential requires offline reset (no changes committed)")
				}
				password, err := auth.HashPassword(credential)
				if err != nil {
					return err
				}
				if err = tx.Model(u).Updates(map[string]interface{}{"password": password, "password_algorithm": "argon2id", "salt": "", "update_time": core.Now()}).Error; err != nil {
					return err
				}
				if err = authing.RecordChange(tx, "migrate_password", u.Id); err != nil {
					return err
				}
				if err = authing.RevokeUser(tx, u.Id); err != nil {
					return err
				}
			}
			return nil
		})
	default:
		return fmt.Errorf("unknown --command")
	}
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch flag.Lookup("command").Value.String() {
	case "delivery-status", "deliver", "delivery-metrics":
		return
	default:
		fmt.Println("completed")
	}
}
