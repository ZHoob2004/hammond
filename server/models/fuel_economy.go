package models

import (
	"time"

	"hammond/db"
)

// Normalized contributions from valid complete full-to-full intervals.
// The consumer can display any supported economy format without averaging
// individual tank ratios or grouping physical consumption by currency.
type FuelEconomyTotals struct {
	DistanceKM float64 `json:"distanceKm"`
	FuelLitres float64 `json:"fuelLitres"`
	Intervals  int     `json:"intervals"`
}

type FuelEconomyDraft struct {
	FillupID        string           `json:"fillupId"`
	Date            time.Time        `json:"date"`
	OdoReading      int              `json:"odoReading"`
	DistanceUnit    *db.DistanceUnit `json:"distanceUnit"`
	FuelQuantity    float32          `json:"fuelQuantity"`
	FuelUnit        *db.FuelUnit     `json:"fuelUnit"`
	IsTankFull      bool             `json:"isTankFull"`
	HasMissedFillup bool             `json:"hasMissedFillup"`
}
