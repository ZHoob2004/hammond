package db_test

import (
	"reflect"
	"strings"
	"testing"

	"hammond/db"

	"gorm.io/gorm"
)

const (
	disableMigration = "2021_06_24_04_42_SetUserDisabledFalse"
	emailMigration   = "2021_02_07_00_09_LowerCaseEmails"
	vinMigration     = "2022_03_08_13_16_AddVIN"
)

func migrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("CONFIG", t.TempDir())
	conn, err := db.Init()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return conn
}

func migrationExec(t *testing.T, conn *gorm.DB, query string, args ...any) {
	t.Helper()
	if err := conn.Exec(query, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func migrationLedger(t *testing.T, conn *gorm.DB) []db.Migration {
	t.Helper()
	var entries []db.Migration
	if err := conn.Order("name, id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	return entries
}

func migrationNames(t *testing.T, conn *gorm.DB, want ...string) {
	t.Helper()
	entries := migrationLedger(t, conn)
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name)
		if entry.ID == "" || entry.Date.IsZero() {
			t.Fatalf("invalid migration entry: %+v", entry)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("migration ledger = %v, want %v", got, want)
	}
}

func TestFreshMigrationsAreRecordedExactlyOnce(t *testing.T) {
	conn := migrationDB(t)
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	migrationNames(t, conn, emailMigration, disableMigration, vinMigration)
	if !conn.Migrator().HasColumn(&db.Vehicle{}, "vin") ||
		!conn.Migrator().HasColumn(&db.Vehicle{}, "distance_unit") ||
		!conn.Migrator().HasColumn(&db.User{}, "fuel_economy_format") {
		t.Fatal("missing current schema fields")
	}
	before := migrationLedger(t, conn)
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if after := migrationLedger(t, conn); !reflect.DeepEqual(before, after) {
		t.Fatalf("repeated startup changed ledger: before=%+v after=%+v", before, after)
	}
}

func TestLegacyMigrationsWithAndWithoutVIN(t *testing.T) {
	for _, hasVIN := range []bool{false, true} {
		name := "without VIN"
		if hasVIN {
			name = "with existing VIN"
		}
		t.Run(name, func(t *testing.T) {
			conn := migrationDB(t)
			migrationExec(t, conn, "CREATE TABLE users (id text, email text, is_disabled integer)")
			migrationExec(t, conn, "INSERT INTO users (id,email,is_disabled) VALUES ('legacy','LEGACY@EXAMPLE.TEST',NULL), ('disabled','DISABLED@EXAMPLE.TEST',1)")
			wantVIN := ""
			if hasVIN {
				wantVIN = "LEGACY-VIN"
				migrationExec(t, conn, "CREATE TABLE vehicles (id text, nickname text, vin text)")
				migrationExec(t, conn, "INSERT INTO vehicles (id,nickname,vin) VALUES ('legacy','Legacy vehicle',?)", wantVIN)
			} else {
				migrationExec(t, conn, "CREATE TABLE vehicles (id text, nickname text)")
				migrationExec(t, conn, "INSERT INTO vehicles (id,nickname) VALUES ('legacy','Legacy vehicle')")
			}

			// An upgrade must not rebuild the legacy users table or discard
			// database objects not declared in GORM's models.
			migrationExec(t, conn, "CREATE INDEX legacy_user_email ON users(email)")
			migrationExec(t, conn, "CREATE TABLE legacy_audit (email text)")
			migrationExec(t, conn, "CREATE TRIGGER legacy_user_audit AFTER UPDATE OF email ON users BEGIN INSERT INTO legacy_audit VALUES (NEW.email); END")
			if err := db.Migrate(); err != nil {
				t.Fatal(err)
			}
			migrationNames(t, conn, emailMigration, disableMigration, vinMigration)
			var auditCount int64
			if err := conn.Raw("SELECT count(*) FROM legacy_audit").Scan(&auditCount).Error; err != nil || auditCount != 2 {
				t.Fatalf("legacy trigger not preserved: count=%d err=%v", auditCount, err)
			}
			var indexCount int64
			if err := conn.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'legacy_user_email'").Scan(&indexCount).Error; err != nil || indexCount != 1 {
				t.Fatalf("legacy index not preserved: count=%d err=%v", indexCount, err)
			}
			var vehicle db.Vehicle
			if err := conn.Where("id = ?", "legacy").First(&vehicle).Error; err != nil {
				t.Fatal(err)
			}
			if vehicle.Nickname != "Legacy vehicle" || vehicle.VIN != wantVIN || vehicle.DistanceUnit != nil {
				t.Fatalf("legacy vehicle changed: %+v", vehicle)
			}
			var users []db.User
			if err := conn.Order("id").Find(&users).Error; err != nil {
				t.Fatal(err)
			}
			if len(users) != 2 || !users[0].IsDisabled || users[0].Email != "disabled@example.test" ||
				users[1].IsDisabled || users[1].Email != "legacy@example.test" ||
				users[1].FuelEconomyFormat != "litre_100km" {
				t.Fatalf("legacy users not migrated correctly: %+v", users)
			}
			// Settings changed after a successful upgrade must not be
			// overwritten by future application startups.
			migrationExec(t, conn, "UPDATE vehicles SET vin = 'PRESERVED', distance_unit = 1 WHERE id = 'legacy'")
			migrationExec(t, conn, "UPDATE users SET is_disabled = 1, fuel_economy_format = 'mpg' WHERE id = 'legacy'")
			before := migrationLedger(t, conn)
			if err := db.Migrate(); err != nil {
				t.Fatal(err)
			}
			if err := conn.Where("id = ?", "legacy").First(&vehicle).Error; err != nil {
				t.Fatal(err)
			}
			if vehicle.VIN != "PRESERVED" || vehicle.DistanceUnit == nil || *vehicle.DistanceUnit != db.KILOMETERS {
				t.Fatalf("repeated migration reset vehicle: %+v", vehicle)
			}
			var user db.User
			if err := conn.Where("id = ?", "legacy").First(&user).Error; err != nil {
				t.Fatal(err)
			}
			if !user.IsDisabled || user.FuelEconomyFormat != "mpg" {
				t.Fatalf("repeated migration reset account: %+v", user)
			}
			if !reflect.DeepEqual(before, migrationLedger(t, conn)) {
				t.Fatal("migration ledger changed on restart")
			}
			migrationExec(t, conn, "UPDATE users SET email = 'preserved@example.test' WHERE id = 'legacy'")
			if err := conn.Raw("SELECT count(*) FROM legacy_audit").Scan(&auditCount).Error; err != nil || auditCount != 3 {
				t.Fatalf("legacy trigger lost on restart: count=%d err=%v", auditCount, err)
			}
			if err := conn.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'legacy_user_email'").Scan(&indexCount).Error; err != nil || indexCount != 1 {
				t.Fatalf("legacy index lost on restart: count=%d err=%v", indexCount, err)
			}
		})
	}
}

func TestPendingMigrationResumesAfterSQLFailure(t *testing.T) {
	conn := migrationDB(t)
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	// Simulate an older database whose historical email/VIN migrations
	// were never recorded. SQLite's unique email index is case-sensitive.
	migrationExec(t, conn, "DELETE FROM migrations WHERE name IN (?, ?)", emailMigration, vinMigration)
	migrationExec(t, conn, "INSERT INTO users (id,email,is_disabled) VALUES ('a','USER@EXAMPLE.TEST',1), ('b','user@example.test',0)")
	err := db.RunMigrations()
	if err == nil || !strings.Contains(err.Error(), emailMigration) || !strings.Contains(err.Error(), "execute migration") {
		t.Fatalf("expected named email migration failure, got %v", err)
	}
	migrationNames(t, conn, disableMigration)
	var email string
	if err := conn.Raw("SELECT email FROM users WHERE id = 'a'").Scan(&email).Error; err != nil {
		t.Fatal(err)
	}
	if email != "USER@EXAMPLE.TEST" {
		t.Fatalf("failed migration changed email: %q", email)
	}

	// Do not silently merge conflicting accounts. Once the conflict is
	// resolved externally, startup can retry and record the pending work.
	migrationExec(t, conn, "UPDATE users SET email = 'other@example.test' WHERE id = 'b'")
	if err := db.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	migrationNames(t, conn, emailMigration, disableMigration, vinMigration)
	var user db.User
	if err := conn.Where("id = ?", "a").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	if user.Email != "user@example.test" || !user.IsDisabled {
		t.Fatalf("retry did not preserve account: %+v", user)
	}
}

func TestMigrationLedgerWriteFailureRollsBackChanges(t *testing.T) {
	conn := migrationDB(t)
	if err := conn.AutoMigrate(&db.Migration{}); err != nil {
		t.Fatal(err)
	}
	migrationExec(t, conn, "CREATE TABLE users (id text, email text, is_disabled integer)")
	migrationExec(t, conn, "INSERT INTO users VALUES ('legacy','LEGACY@EXAMPLE.TEST',NULL)")
	migrationExec(t, conn, "CREATE TABLE vehicles (id text, nickname text)")
	migrationExec(t, conn, "CREATE TRIGGER fail_migration_insert BEFORE INSERT ON migrations BEGIN SELECT RAISE(ABORT, 'synthetic ledger failure'); END")
	err := db.RunMigrations()
	if err == nil || !strings.Contains(err.Error(), disableMigration) || !strings.Contains(err.Error(), "write migration ledger") {
		t.Fatalf("expected ledger failure, got %v", err)
	}
	migrationNames(t, conn)
	var disabledCount int64
	if err := conn.Raw("SELECT count(*) FROM users WHERE is_disabled IS NULL").Scan(&disabledCount).Error; err != nil || disabledCount != 1 {
		t.Fatalf("data migration was not rolled back: count=%d err=%v", disabledCount, err)
	}
	migrationExec(t, conn, "DROP TRIGGER fail_migration_insert")

	// Force ledger failure only at the DDL migration. Previous migrations
	// should commit, but the new column must be rolled back.
	migrationExec(t, conn, "CREATE TRIGGER fail_vin_insert BEFORE INSERT ON migrations WHEN NEW.name = '2022_03_08_13_16_AddVIN' BEGIN SELECT RAISE(ABORT, 'synthetic ledger failure'); END")
	err = db.RunMigrations()
	if err == nil || !strings.Contains(err.Error(), vinMigration) || !strings.Contains(err.Error(), "write migration ledger") {
		t.Fatalf("expected VIN ledger failure, got %v", err)
	}
	migrationNames(t, conn, emailMigration, disableMigration)
	if conn.Migrator().HasColumn(&db.Vehicle{}, "vin") {
		t.Fatal("DDL migration was not rolled back")
	}
	migrationExec(t, conn, "DROP TRIGGER fail_vin_insert")
	if err := db.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	migrationNames(t, conn, emailMigration, disableMigration, vinMigration)
	if !conn.Migrator().HasColumn(&db.Vehicle{}, "vin") {
		t.Fatal("retry did not create VIN column")
	}
}

func TestMigrationFailuresPropagate(t *testing.T) {
	t.Run("ledger lookup", func(t *testing.T) {
		conn := migrationDB(t)
		migrationExec(t, conn, "CREATE TABLE users (id text, email text, is_disabled integer)")
		migrationExec(t, conn, "INSERT INTO users VALUES ('legacy','LEGACY@EXAMPLE.TEST',NULL)")
		err := db.RunMigrations()
		if err == nil || !strings.Contains(err.Error(), "read migration ledger") {
			t.Fatalf("expected missing ledger error, got %v", err)
		}
	})
	t.Run("actual schema migration failure", func(t *testing.T) {
		conn := migrationDB(t)
		if err := conn.AutoMigrate(&db.Migration{}); err != nil {
			t.Fatal(err)
		}
		migrationExec(t, conn, "CREATE TABLE users (id text, email text, is_disabled integer)")
		// Missing vehicles table: unlike a pre-existing VIN column this
		// is a real schema error and must not be recorded as successful.
		err := db.RunMigrations()
		if err == nil || !strings.Contains(err.Error(), vinMigration) || !strings.Contains(err.Error(), "execute migration") {
			t.Fatalf("expected missing vehicles error, got %v", err)
		}
		migrationNames(t, conn, emailMigration, disableMigration)
	})
	t.Run("auto-migrate", func(t *testing.T) {
		conn := migrationDB(t)
		migrationExec(t, conn, "CREATE VIEW attachments AS SELECT 'blocked' AS id")
		if err := db.Migrate(); err == nil || !strings.Contains(err.Error(), "auto-migrate schema") {
			t.Fatalf("expected auto-migration failure, got %v", err)
		}
	})
}
