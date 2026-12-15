package db

import (
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// GORM v1.21.3's smart column migration interprets numbers in column
// defaults (for example "litre_100km") as possible type lengths. The
// pinned SQLite driver then attempts a table rebuild, which also has a
// broken table-name rewrite for valid unquoted legacy CREATE TABLE SQL.
//
// Automatic startup migration is intentionally additive. Keep GORM's
// table, missing-column, and index creation; existing columns must
// only be changed through an explicit, reviewed versioned migration.
// This avoids accidental table rebuilds, loss of custom triggers and
// indexes, or repeatedly rewriting an otherwise up-to-date database.
type additiveSQLiteDialector struct {
	gorm.Dialector
}

func (d additiveSQLiteDialector) Migrator(conn *gorm.DB) gorm.Migrator {
	return additiveSQLiteMigrator{Migrator: d.Dialector.Migrator(conn)}
}

type additiveSQLiteMigrator struct {
	gorm.Migrator
}

func (m additiveSQLiteMigrator) MigrateColumn(_ interface{}, _ *schema.Field, _ gorm.ColumnType) error {
	return nil
}

func migrateSchema(conn *gorm.DB) error {
	// Session copies the GORM configuration; never change the application's
	// normal dialector or explicit migrator behavior.
	session := conn.Session(&gorm.Session{})
	session.Config.Dialector = additiveSQLiteDialector{Dialector: conn.Dialector}
	return session.Transaction(func(tx *gorm.DB) error {
		return tx.AutoMigrate(&Attachment{}, &QuickEntry{}, &User{}, &Vehicle{}, &UserVehicle{}, &VehicleAttachment{}, &Fillup{}, &Expense{}, &Setting{}, &JobLock{}, &Migration{}, &AuthSession{}, &AuthAccessToken{}, &OIDCIdentity{}, &OIDCFlow{}, &ProxyIdentity{})
	})
}
