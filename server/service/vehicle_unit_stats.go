package service

import (
	"math"

	"hammond/db"
	"hammond/models"
)

// Vehicle averages are displayed in the vehicle's configured fuel unit.
// Normalize compatible volumes before aggregation. Never add incompatible
// units or present their sum under a single unit label. Expense and fuel
// cost totals always retain their original amounts and currencies.
func GetUnitNormalizedVehicleStats(vehicle *db.Vehicle) []models.VehicleStatsModel {
	fillups := append([]db.Fillup(nil), vehicle.Fillups...)
	unavailable := make(map[string]bool)
	for i, row := range fillups {
		factor := float64(1)
		if row.FuelUnit != vehicle.FuelUnit {
			from, fromOK := volumeFactor(int(row.FuelUnit))
			to, toOK := volumeFactor(int(vehicle.FuelUnit))
			if !fromOK || !toOK {
				unavailable[row.Currency] = true
				fillups[i].FuelQuantity = 0
				continue
			}
			factor = from / to
		}
		if _, ok := db.FuelUnitDetails[row.FuelUnit]; !ok {
			unavailable[row.Currency] = true
			fillups[i].FuelQuantity = 0
			continue
		}
		quantity, err := bulkFloat(row.FuelQuantity, factor)
		if err != nil {
			unavailable[row.Currency] = true
			quantity = 0
		}
		fillups[i].FuelQuantity = quantity
	}
	model := models.VehicleStatsModel{}
	stats := model.SetStats(&fillups, &vehicle.Expenses)
	for i := range stats {
		s := &stats[i]
		available := s.CountFillups > 0 && !unavailable[s.Currency] &&
			s.AvgFuelQty > 0 &&
			!math.IsInf(float64(s.AvgFuelQty), 0) && !math.IsNaN(float64(s.AvgFuelQty)) &&
			!math.IsInf(float64(s.AvgFuelPrice), 0) && !math.IsNaN(float64(s.AvgFuelPrice))
		s.FuelAveragesAvailable = &available
		if !available {
			s.AvgFuelQty, s.AvgFuelPrice = 0, 0
		}
	}
	return stats
}
