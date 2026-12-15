package service

import (
	"errors"
	"fmt"
	"time"

	"hammond/db"
	"hammond/models"

	"gorm.io/gorm"
)

var (
	ErrFuelEconomyForbidden = errors.New("vehicle access required")
	ErrFuelEconomyInvalid   = errors.New("invalid fuel economy draft")
)

// The new read-only endpoints explicitly verify an active association,
// including shared drivers, without relying on the legacy detail endpoint
// or granting access just because a user is an administrator.
func economyHistory(tx *gorm.DB, vehicleID, userID string) ([]db.Fillup, error) {
	var count int64
	err := tx.Table("user_vehicles").
		Joins("JOIN vehicles ON vehicles.id = user_vehicles.vehicle_id").
		Joins("JOIN users ON users.id = user_vehicles.user_id").
		Where("user_vehicles.vehicle_id = ? AND user_vehicles.user_id = ?", vehicleID, userID).
		Where("user_vehicles.deleted_at IS NULL AND vehicles.deleted_at IS NULL AND users.deleted_at IS NULL AND COALESCE(users.is_disabled, 0) = 0").
		Count(&count).Error
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, ErrFuelEconomyForbidden
	}
	var rows []db.Fillup
	err = tx.Where("vehicle_id = ? AND deleted_at IS NULL", vehicleID).Find(&rows).Error
	return rows, err
}

func addInterval(totals *models.FuelEconomyTotals, row models.MileageModel) {
	if !positiveFinite(row.IntervalDistanceKM) || !positiveFinite(row.IntervalFuelLitres) {
		return
	}
	totals.DistanceKM += row.IntervalDistanceKM
	totals.FuelLitres += row.IntervalFuelLitres
	totals.Intervals++
}

func GetFuelEconomyTotals(vehicleID, userID string) (models.FuelEconomyTotals, error) {
	var result models.FuelEconomyTotals
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		rows, err := economyHistory(tx, vehicleID, userID)
		if err != nil {
			return err
		}
		observations, err := calculateMileage(rows, time.Time{}, "mpg")
		if err != nil {
			return err
		}
		for _, row := range observations {
			addInterval(&result, row)
		}
		return nil
	})
	return result, err
}

func PreviewFuelEconomy(vehicleID, userID string, draft models.FuelEconomyDraft) (models.FuelEconomyTotals, error) {
	var result models.FuelEconomyTotals
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		rows, err := economyHistory(tx, vehicleID, userID)
		if err != nil {
			return err
		}
		// Incomplete or missed fills cannot close a valid interval.
		if !draft.IsTankFull || draft.HasMissedFillup {
			return nil
		}
		if draft.Date.IsZero() || draft.OdoReading <= 0 ||
			draft.DistanceUnit == nil || !validDistanceUnit(*draft.DistanceUnit) ||
			draft.FuelUnit == nil || !positiveFinite(float64(draft.FuelQuantity)) {
			return ErrFuelEconomyInvalid
		}
		if _, ok := volumeFactor(int(*draft.FuelUnit)); !ok {
			return ErrFuelEconomyInvalid
		}

		// A new draft sorts after existing records on an identical date
		// and reading. An edit keeps the original creation time and ID,
		// replaces that record, and may move it earlier in the history.
		id, created := "__draft__", time.Now()
		if draft.FillupID != "" {
			found := false
			for i, row := range rows {
				if row.ID == draft.FillupID {
					id, created = row.ID, row.CreatedAt
					rows = append(rows[:i], rows[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("%w: fillup not found in vehicle", ErrFuelEconomyInvalid)
			}
		}
		full := true
		candidate := db.Fillup{
			Base: db.Base{ID: id, CreatedAt: created},
			VehicleID: vehicleID, Date: draft.Date, OdoReading: draft.OdoReading,
			DistanceUnit: *draft.DistanceUnit, FuelUnit: *draft.FuelUnit,
			FuelQuantity: draft.FuelQuantity, IsTankFull: &full,
		}
		rows = append(rows, candidate)
		observations, err := calculateMileage(rows, time.Time{}, "mpg")
		if err != nil {
			return err
		}
		for _, row := range observations {
			if row.FillupID == id {
				addInterval(&result, row)
				break
			}
		}
		return nil
	})
	return result, err
}
