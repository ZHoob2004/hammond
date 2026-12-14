package models

import "hammond/db"

type UpdateSettingModel struct {
	FuelEconomyFormat *string `json:"fuelEconomyFormat" form:"fuelEconomyFormat"`
	Currency     string           `json:"currency" form:"currency" query:"currency"`
	DateFormat   string           `json:"dateFormat" form:"dateFormat" query:"dateFormat"`
	DistanceUnit *db.DistanceUnit `json:"distanceUnit" form:"distanceUnit" query:"distanceUnit" `
}

type ClarksonMigrationModel struct {
	Url string `json:"url" form:"url" query:"url"`
}
