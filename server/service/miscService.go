package service

import (
	"fmt"

	"hammond/db"
)

func CanInitializeSystem() (bool, error) {
	return db.CanInitializeSystem()
}

func UpdateSettings(currency string, distanceUnit db.DistanceUnit) error {
	setting := db.GetOrCreateSetting()
	setting.Currency = currency
	setting.DistanceUnit = distanceUnit
	return db.UpdateSettings(setting)
}
func UpdateUserSettings(userId, currency string, distanceUnit db.DistanceUnit, dateFormat string, fuelEconomyFormat *string) error {
	if fuelEconomyFormat != nil && !db.ValidFuelEconomyFormat(*fuelEconomyFormat) {
		return fmt.Errorf("unsupported fuel economy format: %q", *fuelEconomyFormat)
	}
	user, err := db.GetUserById(userId)
	if err != nil {
		return err
	}

	user.Currency = currency
	user.DistanceUnit = distanceUnit
	user.DateFormat = dateFormat
	if fuelEconomyFormat != nil {
		user.FuelEconomyFormat = *fuelEconomyFormat
	}
	return db.UpdateUser(user)
}

func GetSettings() *db.Setting {
	return db.GetOrCreateSetting()
}
