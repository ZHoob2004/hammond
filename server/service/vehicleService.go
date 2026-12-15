package service

import (
	"fmt"
	"math"

	"hammond/common"
	"hammond/db"
	"hammond/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateVehicle(model models.CreateVehicleRequest, userId string) (*db.Vehicle, error) {
	if model.DistanceUnit.Value != nil && !validDistanceUnit(*model.DistanceUnit.Value) { return nil, fmt.Errorf("unsupported distance unit: %d", *model.DistanceUnit.Value) }
	vehicle := db.Vehicle{
		Nickname:          model.Nickname,
		Registration:      model.Registration,
		Model:             model.Model,
		VIN:               model.VIN,
		Make:              model.Make,
		YearOfManufacture: model.YearOfManufacture,
		EngineSize:        model.EngineSize,
		FuelUnit:          *model.FuelUnit,
		FuelType:          *model.FuelType,
		DistanceUnit:      model.DistanceUnit.Value,
	}

	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit(clause.Associations).Create(&vehicle).Error; err != nil {
			return err
		}
		return tx.Omit(clause.Associations).Create(&db.UserVehicle{
			UserID: userId, VehicleID: vehicle.ID, IsOwner: true,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &vehicle, nil

}

func GetVehicleOwner(vehicleId string) (string, error) {
	return db.GetVehicleOwner(vehicleId)
}

func GetVehicleUsers(vehicleId string) (*[]db.UserVehicle, error) {
	return db.GetVehicleUsers(vehicleId)
}
func CanDeleteVehicle(vehicleID, userID string) (bool, error) {
	return db.VehicleOwnedBy(db.DB, vehicleID, userID)
}

func DeleteVehicle(vehicleID, userID string) error {
	return db.DB.Transaction(func(tx *gorm.DB) error {
		ok, err := db.VehicleOwnedBy(tx, vehicleID, userID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("vehicle owner required")
		}
		for _, model := range []interface{}{&db.Expense{}, &db.Fillup{}, &db.VehicleAttachment{}, &db.UserVehicle{}} {
			if err := tx.Where("vehicle_id = ?", vehicleID).Delete(model).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", vehicleID).Delete(&db.Vehicle{}).Error
	})
}

func ShareVehicle(vehicleID, ownerID, userID string) error {
	return db.ShareVehicle(vehicleID, ownerID, userID)
}
func TransferVehicle(vehicleID, ownerID, newUserID string) error {
	return db.TransferVehicle(vehicleID, ownerID, newUserID)
}
func UnshareVehicle(vehicleID, ownerID, userID string) error {
	return db.UnshareVehicle(vehicleID, ownerID, userID)
}

func GetVehicleById(vehicleID string) (*db.Vehicle, error) {
	return db.GetVehicleById(vehicleID)
}
// GetVehicleByIdForUser supplies the request-specific, read-only ownership
// flag without changing the general-purpose vehicle lookup.
func GetVehicleByIdForUser(vehicleID, userID string) (*db.Vehicle, error) {
	vehicle, err := GetVehicleById(vehicleID)
	if err != nil {
		return nil, err
	}
	vehicle.IsOwner, err = db.VehicleOwnedBy(db.DB, vehicleID, userID)
	if err != nil {
		return nil, err
	}
	return vehicle, nil
}

func GetFillupsByVehicleId(vehicleId string) (*[]db.Fillup, error) {
	return db.GetFillupsByVehicleId(vehicleId)
}
func GetExpensesByVehicleId(vehicleId string) (*[]db.Expense, error) {
	return db.GetExpensesByVehicleId(vehicleId)
}
func GetFillupById(fillupId string) (*db.Fillup, error) {
	return db.GetFillupById(fillupId)
}
func GetExpenseById(expenseId string) (*db.Expense, error) {
	return db.GetExpenseById(expenseId)
}
func UpdateVehicle(vehicleID, userID string, model models.UpdateVehicleRequest) error {
	fields := map[string]interface{}{
		"nickname": model.Nickname, "registration": model.Registration,
		"vin": model.VIN, "model": model.Model, "make": model.Make,
		"year_of_manufacture": model.YearOfManufacture, "engine_size": model.EngineSize,
		"fuel_unit": *model.FuelUnit, "fuel_type": *model.FuelType,
	}
	if model.DistanceUnit.Present {
		if model.DistanceUnit.Value != nil && !validDistanceUnit(*model.DistanceUnit.Value) {
			return fmt.Errorf("unsupported distance unit: %d", *model.DistanceUnit.Value)
		}
		fields["distance_unit"] = model.DistanceUnit.Value
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		ok, err := db.VehicleOwnedBy(tx, vehicleID, userID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("vehicle owner required")
		}
		return tx.Model(&db.Vehicle{}).Omit(clause.Associations).
			Where("id = ? AND deleted_at IS NULL", vehicleID).Updates(fields).Error
	})
}
func GetAllVehicles() (*[]db.Vehicle, error) {
	return db.GetAllVehicles("")
}

func GetUserVehicles(id string) (*[]db.Vehicle, error) {
	return db.GetUserVehicles(id)
}

func validDistanceUnit(unit db.DistanceUnit) bool {
	return unit == db.MILES || unit == db.KILOMETERS
}

func resolveEntryDistanceUnit(vehicleID string, requested *db.DistanceUnit, fallback db.DistanceUnit) (db.DistanceUnit, error) {
	var vehicle db.Vehicle
	if err := db.DB.Select("distance_unit").Where("id = ? AND deleted_at IS NULL", vehicleID).First(&vehicle).Error; err != nil {
		return fallback, err
	}
	unit := fallback
	if vehicle.DistanceUnit != nil {
		unit = *vehicle.DistanceUnit
	}
	if requested != nil {
		unit = *requested
	}
	if !validDistanceUnit(unit) {
		return unit, fmt.Errorf("unsupported distance unit: %d", unit)
	}
	return unit, nil
}

func editedDistanceUnit(stored db.DistanceUnit, requested *db.DistanceUnit) (db.DistanceUnit, error) {
	if requested == nil {
		return stored, nil
	}
	if !validDistanceUnit(*requested) {
		return stored, fmt.Errorf("unsupported distance unit: %d", *requested)
	}
	return *requested, nil
}

func CreateFillup(model models.CreateFillupRequest) (*db.Fillup, error) {

	user, err := db.GetUserById(model.UserID)
	if err != nil {
		return nil, err
	}

	unit, err := resolveEntryDistanceUnit(model.VehicleID, model.DistanceUnit, user.DistanceUnit)
	if err != nil { return nil, err }

	fillup := db.Fillup{
		VehicleID:       model.VehicleID,
		FuelUnit:        *model.FuelUnit,
		FuelQuantity:    model.FuelQuantity,
		PerUnitPrice:    model.PerUnitPrice,
		TotalAmount:     model.TotalAmount,
		OdoReading:      model.OdoReading,
		IsTankFull:      model.IsTankFull,
		HasMissedFillup: model.HasMissedFillup,
		Comments:        model.Comments,
		FillingStation:  model.FillingStation,
		UserID:          model.UserID,
		Date:            model.Date,
		Currency:        user.Currency,
		DistanceUnit: unit,
		FuelSubType:     model.FuelSubType,
		Source:          "API",
	}

	tx := db.DB.Create(&fillup)
	if tx.Error != nil {
		return nil, tx.Error
	}

	return &fillup, nil

}

func CreateExpense(model models.CreateExpenseRequest) (*db.Expense, error) {
	user, err := db.GetUserById(model.UserID)
	if err != nil {
		return nil, err
	}

	unit, err := resolveEntryDistanceUnit(model.VehicleID, model.DistanceUnit, user.DistanceUnit)
	if err != nil { return nil, err }

	expense := db.Expense{
		VehicleID:    model.VehicleID,
		Amount:       model.Amount,
		OdoReading:   model.OdoReading,
		ExpenseType:  model.ExpenseType,
		Comments:     model.Comments,
		UserID:       model.UserID,
		Date:         model.Date,
		Currency:     user.Currency,
		DistanceUnit: unit,
		Source:       "API",
	}

	tx := db.DB.Create(&expense)
	if tx.Error != nil {
		return nil, tx.Error
	}

	return &expense, nil

}

func UpdateFillup(fillupId string, model models.UpdateFillupRequest) error {
	toUpdate, err := GetFillupById(fillupId)
	if err != nil {
		return err
	}
	unit, err := editedDistanceUnit(toUpdate.DistanceUnit, model.DistanceUnit)
	if err != nil {
		return err
	}
	// A single row-scoped map update preserves explicitly supplied zero
	// values. Never use a preloaded record as the GORM model: its vehicle
	// and user associations must not be saved as a side effect of editing.
	fields := map[string]interface{}{
		"vehicle_id": model.VehicleID, "fuel_unit": *model.FuelUnit,
		"fuel_quantity": model.FuelQuantity, "per_unit_price": model.PerUnitPrice,
		"total_amount": model.TotalAmount, "odo_reading": model.OdoReading,
		"user_id": model.UserID, "date": model.Date,
	}
	if model.IsTankFull != nil {
		fields["is_tank_full"] = *model.IsTankFull
	}
	if model.HasMissedFillup != nil {
		fields["has_missed_fillup"] = *model.HasMissedFillup
	}
	// Preserve the prior API's treatment of omitted optional strings.
	if model.Comments != "" {
		fields["comments"] = model.Comments
	}
	if model.FillingStation != "" {
		fields["filling_station"] = model.FillingStation
	}
	if model.FuelSubType != "" {
		fields["fuel_sub_type"] = model.FuelSubType
	}
	if model.DistanceUnit != nil {
		fields["distance_unit"] = unit
	}
	return db.DB.Model(&db.Fillup{}).Omit(clause.Associations).
		Where("id = ?", fillupId).Updates(fields).Error
}

func UpdateExpense(expenseId string, model models.UpdateExpenseRequest) error {
	toUpdate, err := GetExpenseById(expenseId)
	if err != nil {
		return err
	}
	unit, err := editedDistanceUnit(toUpdate.DistanceUnit, model.DistanceUnit)
	if err != nil {
		return err
	}
	fields := map[string]interface{}{
		"vehicle_id": model.VehicleID, "amount": model.Amount,
		"odo_reading": model.OdoReading, "user_id": model.UserID, "date": model.Date,
	}
	if model.ExpenseType != "" {
		fields["expense_type"] = model.ExpenseType
	}
	if model.Comments != "" {
		fields["comments"] = model.Comments
	}
	if model.DistanceUnit != nil {
		fields["distance_unit"] = unit
	}
	return db.DB.Model(&db.Expense{}).Omit(clause.Associations).
		Where("id = ?", expenseId).Updates(fields).Error
}

func DeleteFillupById(fillupId string) error {
	return db.DeleteFillupById(fillupId)
}
func DeleteExpenseById(expenseId string) error {
	return db.DeleteExpenseById(expenseId)
}

func CreateVehicleAttachment(vehicleId, attachmentId, title string) error {
	model := &db.VehicleAttachment{
		AttachmentID: attachmentId,
		VehicleID:    vehicleId,
		Title:        title,
	}
	return db.DB.Create(model).Error
}
func GetVehicleAttachments(vehicleId string) (*[]db.Attachment, error) {

	return db.GetVehicleAttachments(vehicleId)
}
func GetDistinctFuelSubtypesForVehicle(vehicleId string) ([]string, error) {
	var names []string
	tx := db.DB.Model(&db.Fillup{}).Where("vehicle_id=? and fuel_sub_type is not null AND deleted_at IS NULL", vehicleId).Distinct().Pluck("fuel_sub_type", &names)
	return names, tx.Error
}

// GetLatestOdoReadingForVehicle returns the latest positive reading from
// either history in the caller's distance unit. Date is primary, so an
// old reading does not override a newer reset or replacement.
func GetLatestOdoReadingForVehicle(vehicleId string, unit db.DistanceUnit) (int, error) {
	if unit != db.MILES && unit != db.KILOMETERS {
		return 0, fmt.Errorf("unsupported target distance unit: %d", unit)
	}
	var reading struct {
		OdoReading int
		DistanceUnit db.DistanceUnit
	}
	result := db.DB.Raw(`
		SELECT odo_reading, distance_unit FROM (
			SELECT odo_reading, distance_unit, date, created_at, id FROM fillups
			WHERE vehicle_id = ? AND deleted_at IS NULL AND odo_reading > 0
			UNION ALL
			SELECT odo_reading, distance_unit, date, created_at, id FROM expenses
			WHERE vehicle_id = ? AND deleted_at IS NULL AND odo_reading > 0
		)
		ORDER BY julianday(date) DESC,
			CASE distance_unit WHEN 0 THEN odo_reading * 1.609344 ELSE odo_reading END DESC,
			julianday(created_at) DESC, id DESC
		LIMIT 1`, vehicleId, vehicleId).Scan(&reading)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected == 0 {
		return 0, nil
	}
	if reading.DistanceUnit != db.MILES && reading.DistanceUnit != db.KILOMETERS {
		return 0, fmt.Errorf("unsupported recorded distance unit: %d", reading.DistanceUnit)
	}
	if reading.DistanceUnit == unit {
		return reading.OdoReading, nil
	}
	value := float64(reading.OdoReading)
	if unit == db.KILOMETERS {
		value *= common.KmPerMile
	} else {
		value /= common.KmPerMile
	}
	// Alerts should not fire before the requested reading is reached.
	return int(math.Floor(value + 1e-9)), nil
}

func GetUserStats(userId string, model models.UserStatsQueryModel) ([]models.VehicleStatsModel, error) {

	vehicles, err := GetUserVehicles(userId)
	if err != nil {
		return nil, err
	}

	var vehicleIds []string
	for _, v := range *vehicles {
		vehicleIds = append(vehicleIds, v.ID)
	}

	expenses, err := db.FindExpensesForDateRange(vehicleIds, model.Start, model.End)
	if err != nil {
		return nil, err
	}
	fillups, err := db.FindFillupsForDateRange(vehicleIds, model.Start, model.End)
	if err != nil {
		return nil, err
	}
	toReturn := models.VehicleStatsModel{}
	stats := toReturn.SetStats(fillups, expenses)

	return stats, nil
}
