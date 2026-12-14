package db

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type localMigration struct {
	Name           string
	Query          string
	AlreadyApplied func(*gorm.DB) (bool, error)
}

var migrations = []localMigration{
	{
		Name: "2021_06_24_04_42_SetUserDisabledFalse",
		// Initialize legacy NULL values without re-enabling explicitly
		// disabled accounts if the old migration ledger is incomplete.
		Query: "UPDATE users SET is_disabled = 0 WHERE is_disabled IS NULL",
	},
	{
		Name:  "2021_02_07_00_09_LowerCaseEmails",
		Query: "UPDATE users SET email = lower(email)",
	},
	{
		Name:           "2022_03_08_13_16_AddVIN",
		Query:          "ALTER TABLE vehicles ADD COLUMN vin text",
		AlreadyApplied: vehicleVINExists,
	},
}

// AutoMigrate may already have created VIN. Inspect the SQLite schema
// rather than ignoring duplicate-column errors (which could conceal
// other failures). PRAGMA returns actual errors to the caller.
func vehicleVINExists(tx *gorm.DB) (bool, error) {
	var columns []struct {
		Name string
	}
	if err := tx.Raw("PRAGMA table_info('vehicles')").Scan(&columns).Error; err != nil {
		return false, err
	}
	for _, column := range columns {
		if strings.EqualFold(column.Name, "vin") {
			return true, nil
		}
	}
	return false, nil
}

// RunMigrations applies pending historical migrations in their existing
// order. A failure stops the run; completed migrations remain recorded
// so the next startup can resume safely.
func RunMigrations() error {
	for _, mig := range migrations {
		if err := executeAndSaveMigration(mig); err != nil {
			return fmt.Errorf("migration %s: %w", mig.Name, err)
		}
	}
	return nil
}

// Each migration and its ledger entry commit together. SQLite supports
// transactional DDL, so a failed ledger write also rolls back ADD COLUMN.
func executeAndSaveMigration(mig localMigration) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&Migration{}).Where("name = ?", mig.Name).Count(&count).Error; err != nil {
			return fmt.Errorf("read migration ledger: %w", err)
		}
		if count > 0 {
			return nil
		}

		applied := false
		if mig.AlreadyApplied != nil {
			var err error
			applied, err = mig.AlreadyApplied(tx)
			if err != nil {
				return fmt.Errorf("inspect schema: %w", err)
			}
		}
		if !applied {
			if err := tx.Exec(mig.Query).Error; err != nil {
				return fmt.Errorf("execute migration: %w", err)
			}
		}

		if err := tx.Create(&Migration{Date: time.Now(), Name: mig.Name}).Error; err != nil {
			return fmt.Errorf("write migration ledger: %w", err)
		}
		return nil
	})
}
