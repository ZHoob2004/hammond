package db

import (
	"fmt"
	"log"
	"os"
	"path"

	"gorm.io/driver/sqlite"

	"gorm.io/gorm"
)

//DB is
var DB *gorm.DB

//Init is used to Initialize Database
func Init() (*gorm.DB, error) {
	// github.com/mattn/go-sqlite3
	configPath := os.Getenv("CONFIG")
	dbPath := path.Join(configPath, "hammond.db")
	log.Println(dbPath)
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		fmt.Println("db err: ", err)
		return nil, err
	}

	localDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get SQLite connection: %w", err)
	}
	localDB.SetMaxIdleConns(10)
	//db.LogMode(true)
	DB = db
	return DB, nil
}

// Migrate updates the current schema and applies historical migrations.
// Never start serving requests if any migration step failed.
func Migrate() error {
	if err := DB.AutoMigrate(&Attachment{}, &QuickEntry{}, &User{}, &Vehicle{}, &UserVehicle{}, &VehicleAttachment{}, &Fillup{}, &Expense{}, &Setting{}, &JobLock{}, &Migration{}); err != nil {
		return fmt.Errorf("auto-migrate schema: %w", err)
	}
	if err := DB.SetupJoinTable(&User{}, "Vehicles", &UserVehicle{}); err != nil {
		return fmt.Errorf("configure user/vehicle join table: %w", err)
	}
	if err := DB.SetupJoinTable(&Vehicle{}, "Attachments", &VehicleAttachment{}); err != nil {
		return fmt.Errorf("configure vehicle/attachment join table: %w", err)
	}
	return RunMigrations()
}

// Using this function to get a connection, you can create your connection pool here.
func GetDB() *gorm.DB {
	return DB
}
