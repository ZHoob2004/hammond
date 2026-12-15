package db

import (
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/clause"

	"gorm.io/driver/mysql"

	"gorm.io/gorm"
)

func CanMigrate(connectionString string) (bool, interface{}, error) {

	canInitialize, err := CanInitializeSystem()
	if !canInitialize {
		return canInitialize, nil, err
	}

	cdb, err := gorm.Open(mysql.Open(connectionString), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return false, nil, err
	}

	sqlDB, err := cdb.DB()
	if err != nil {
		return false, nil, err
	}
	defer sqlDB.Close()

	var usersCount, vehiclesCount, fuelCount int64
	tx := cdb.Table("Users").Count(&usersCount)
	if tx.Error != nil {
		return false, nil, tx.Error
	}
	tx = cdb.Table("Vehicles").Count(&vehiclesCount)
	if tx.Error != nil {
		return false, nil, tx.Error
	}
	tx = cdb.Table("Fuel").Count(&fuelCount)
	if tx.Error != nil {
		return false, nil, tx.Error
	}
	data := struct {
		Users    int64 `json:"users"`
		Vehicles int64 `json:"vehicles"`
		Fillups  int64 `json:"fillups"`
	}{
		Vehicles: vehiclesCount,
		Users:    usersCount,
		Fillups:  fuelCount,
	}

	return true, data, nil
}

func MigrateClarkson(connectionString string) (bool, error) {
	canInitialize, err := CanInitializeSystem()
	if !canInitialize {
		return canInitialize, err
	}

	//dsn := "user:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4&parseTime=True&loc=Local"
	cdb, err := gorm.Open(mysql.Open(connectionString), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return false, err
	}
	sqlDB, err := cdb.DB()
	if err != nil {
		return false, err
	}
	defer sqlDB.Close()

	/////Models
	type CUser struct {
		ID                  string `gorm:"column:id"`
		Email               string `gorm:"column:email"`
		Username            string `gorm:"column:username"`
		Password            string `gorm:"column:password"`
		Admin               bool   `gorm:"column:admin"`
		FuelUnit            int    `gorm:"column:fuelUnit"`
		DistanceUnit        int    `gorm:"column:distanceUnit"`
		FuelConsumptionUnit int    `gorm:"column:fuelConsumptionUnit"`
		CurrencyUnit        int    `gorm:"column:currencyUnit"`
	}

	type CVehicle struct {
		ID                string `gorm:"column:id"`
		User              string
		Name              string
		Registration      string
		Make              string
		Model             string
		YearOfManufacture int `gorm:"column:yearOfManufacture"`
		Vin               string
		EngineSizeCC      int `gorm:"column:engineSizeCC"`
		FuelType          int `gorm:"column:fuelType"`
	}

	type CFuel struct {
		ID              string    `gorm:"column:id"`
		Vehicle         string    `gorm:"column:vehicle"`
		Date            time.Time `gorm:"column:date"`
		FuelAmount      float32   `gorm:"column:fuelAmount"`
		TotalCost       float32   `gorm:"column:totalCost"`
		FuelUnitCost    float32   `gorm:"column:fuelUnitCost"`
		OdometerReading int       `gorm:"column:odometerReading"`
		Notes           string    `gorm:"column:notes"`
		FullTank        bool      `gorm:"column:fullTank"`
		MissedFillup    bool      `gorm:"column:missedFillUp"`
	}

	distanceUnitMap := map[int]DistanceUnit{
		1: MILES,
		2: KILOMETERS,
	}

	fuelTypeMap := map[int]FuelType{
		1: PETROL,
		2: DIESEL,
		3: ETHANOL,
		4: LPG,
	}

	fuelUnitsMap := map[int]FuelUnit{
		1: LITRE,
		2: GALLON,
		3: US_GALLON,
	}
	currencyMap := map[int]string{
		1: "GBP",
		2: "USD",
		3: "EUR",
		4: "AUD",
		5: "CAD",
	}

	var allUsers []CUser
	var allVehicles []CVehicle
	var allFillups []CFuel
	if err := cdb.Table("Users").Find(&allUsers).Error; err != nil {
		return false, err
	}
	if err := cdb.Table("Vehicles").Find(&allVehicles).Error; err != nil {
		return false, err
	}
	if err := cdb.Table("Fuel").Find(&allFillups).Error; err != nil {
		return false, err
	}

	err = DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("users").Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return ErrAlreadyInitialized
		}
		newUsers := make(map[string]User)
		oldUsers := make(map[string]CUser)
		var admin *User
		for _, row := range allUsers {
			// Preserve compatible hashes. Never set a shared or known
			// default password on imported accounts.
			cost, err := bcrypt.Cost([]byte(row.Password))
			if err != nil || cost > 16 || len(row.Password) != 60 {
				return errors.New("Clarkson account has an unsupported password hash")
			}
			role := USER
			if row.Admin {
				role = ADMIN
			}
			user := User{
				Email: strings.ToLower(row.Email), Name: row.Username, Role: role,
				Password: row.Password, Currency: currencyMap[row.CurrencyUnit],
				DistanceUnit: distanceUnitMap[row.DistanceUnit], DateFormat: "MM/dd/yyyy",
			}
			if err := tx.Omit(clause.Associations).Create(&user).Error; err != nil {
				return err
			}
			newUsers[row.ID], oldUsers[row.ID] = user, row
			if row.Admin && admin == nil {
				copy := user
				admin = &copy
			}
		}
		if admin == nil {
			return errors.New("Clarkson database must contain an administrator")
		}
		var setting Setting
		err := tx.First(&setting).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if setting.ID == "" {
			if err := tx.Create(&setting).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&Setting{}).Where("id = ?", setting.ID).
			Updates(map[string]interface{}{"currency": admin.Currency, "distance_unit": admin.DistanceUnit}).Error; err != nil {
			return err
		}

		newVehicles := make(map[string]Vehicle)
		owners := make(map[string]User)
		for _, row := range allVehicles {
			owner, ok := newUsers[row.User]
			if !ok {
				return errors.New("Clarkson vehicle has no valid owner")
			}
			vehicle := Vehicle{
				Nickname: row.Name, Registration: row.Registration, VIN: row.Vin,
				Model: row.Model, Make: row.Make, YearOfManufacture: row.YearOfManufacture,
				EngineSize: float32(row.EngineSizeCC), FuelUnit: fuelUnitsMap[oldUsers[row.User].FuelUnit],
				FuelType: fuelTypeMap[row.FuelType],
			}
			if err := tx.Omit(clause.Associations).Create(&vehicle).Error; err != nil {
				return err
			}
			if err := tx.Omit(clause.Associations).Create(&UserVehicle{
				UserID: owner.ID, VehicleID: vehicle.ID, IsOwner: true,
			}).Error; err != nil {
				return err
			}
			newVehicles[row.ID], owners[row.ID] = vehicle, owner
		}
		for _, row := range allFillups {
			vehicle, ok := newVehicles[row.Vehicle]
			if !ok {
				return errors.New("Clarkson fillup has no valid vehicle")
			}
			owner := owners[row.Vehicle]
			fillup := Fillup{
				VehicleID: vehicle.ID, FuelUnit: vehicle.FuelUnit,
				FuelQuantity: row.FuelAmount, PerUnitPrice: row.FuelUnitCost,
				TotalAmount: row.TotalCost, OdoReading: row.OdometerReading,
				IsTankFull: &row.FullTank, HasMissedFillup: &row.MissedFillup,
				Comments: row.Notes, UserID: owner.ID, Date: row.Date,
				Currency: owner.Currency, DistanceUnit: owner.DistanceUnit,
			}
			if err := tx.Omit(clause.Associations).Create(&fillup).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return err == nil, err
}
