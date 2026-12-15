package service

import (
	"fmt"

	"hammond/db"
)

func CanInitializeSystem() (bool, error) {
	return db.CanInitializeSystem()
}

func UpdateSettings(currency string, distanceUnit db.DistanceUnit) error {
	if !validDistanceUnit(distanceUnit) || currency == "" {
		return fmt.Errorf("currency and valid distance unit required")
	}
	setting := db.GetOrCreateSetting()
	setting.Currency = currency
	setting.DistanceUnit = distanceUnit
	return db.UpdateSettings(setting)
}
func UpdateUserSettings(userId, currency string, distanceUnit db.DistanceUnit, dateFormat string, fuelEconomyFormat *string) error {
	if fuelEconomyFormat != nil && !db.ValidFuelEconomyFormat(*fuelEconomyFormat) {
		return fmt.Errorf("unsupported fuel economy format: %q", *fuelEconomyFormat)
	}
	if !validDistanceUnit(distanceUnit) || currency == "" {
		return fmt.Errorf("currency and valid distance unit required")
	}
	fields := map[string]interface{}{"currency": currency, "distance_unit": distanceUnit, "date_format": dateFormat}
	if fuelEconomyFormat != nil {
		fields["fuel_economy_format"] = *fuelEconomyFormat
	}
	result := db.DB.Model(&db.User{}).Where("id = ? AND deleted_at IS NULL AND COALESCE(is_disabled, 0) = 0", userId).Updates(fields)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrInvalidSession
	}
	return nil
}

func GetSettings() *db.Setting {
	return db.GetOrCreateSetting()
}
