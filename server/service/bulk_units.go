package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/models"

	"gorm.io/gorm"
)

var (
	ErrBulkUnitForbidden = errors.New("only the vehicle owner can correct historical units")
	ErrBulkUnitInvalid   = errors.New("invalid bulk unit correction")
	ErrBulkUnitStale     = errors.New("history changed; generate a new preview")
)

func bulkInvalid(message string) error {
	return fmt.Errorf("%w: %s", ErrBulkUnitInvalid, message)
}

func volumeFactor(unit int) (float64, bool) {
	switch db.FuelUnit(unit) {
	case db.LITRE:
		return 1, true
	case db.GALLON:
		return common.LitresPerImperialGallon, true
	case db.US_GALLON:
		return common.LitresPerUSGallon, true
	default:
		return 0, false
	}
}

func bulkFactor(req models.BulkUnitRequest) (float64, error) {
	if req.FromUnit == nil || req.ToUnit == nil || *req.FromUnit == *req.ToUnit {
		return 0, bulkInvalid("select two different units")
	}
	if req.Mode != "relabel" && req.Mode != "convert" {
		return 0, bulkInvalid("select relabel or convert")
	}
	var factor float64
	switch req.Kind {
	case "fuel":
		if _, ok := db.FuelUnitDetails[db.FuelUnit(*req.FromUnit)]; !ok {
			return 0, bulkInvalid("unknown source fuel unit")
		}
		if _, ok := db.FuelUnitDetails[db.FuelUnit(*req.ToUnit)]; !ok {
			return 0, bulkInvalid("unknown target fuel unit")
		}
		// Metadata corrections do not convert physical dimensions. An
		// explicit relabel can repair any supported incorrectly tagged unit.
		if req.Mode == "relabel" {
			return 1, nil
		}
		from, a := volumeFactor(*req.FromUnit)
		to, b := volumeFactor(*req.ToUnit)
		if !a || !b {
			return 0, bulkInvalid("only compatible liquid volume units are supported")
		}
		factor = from / to
	case "odometer":
		from, to := db.DistanceUnit(*req.FromUnit), db.DistanceUnit(*req.ToUnit)
		if !validDistanceUnit(from) || !validDistanceUnit(to) {
			return 0, bulkInvalid("only miles and kilometers are supported")
		}
		factor = common.KmPerMile
		if from == db.KILOMETERS {
			factor = 1 / factor
		}
	default:
		return 0, bulkInvalid("select fuel or odometer")
	}
	if req.Mode == "relabel" {
		return 1, nil
	}
	return factor, nil
}

func bulkDateBounds(req models.BulkUnitRequest) (time.Time, time.Time, error) {
	var from, until time.Time
	var err error
	if req.FromDate != "" {
		from, err = time.Parse("2006-01-02", req.FromDate)
		if err != nil {
			return from, until, bulkInvalid("invalid start date")
		}
	}
	if req.ToDate != "" {
		until, err = time.Parse("2006-01-02", req.ToDate)
		if err != nil {
			return from, until, bulkInvalid("invalid end date")
		}
		until = until.AddDate(0, 0, 1)
	}
	if !from.IsZero() && !until.IsZero() && !from.Before(until) {
		return from, until, bulkInvalid("start date must not be after end date")
	}
	return from, until, nil
}

// Restrict every query to the active vehicle, original stored unit and
// requested dates. NULL/deleted records are never selected.
func bulkScope(tx *gorm.DB, vehicleID, column string, unit int, from, until time.Time) *gorm.DB {
	q := tx.Where("vehicle_id = ? AND deleted_at IS NULL", vehicleID).
		Where(column+" = ?", unit)
	if !from.IsZero() {
		q = q.Where("julianday(date) >= julianday(?)", from.Format(time.RFC3339Nano))
	}
	if !until.IsZero() {
		q = q.Where("julianday(date) < julianday(?)", until.Format(time.RFC3339Nano))
	}
	return q.Order("id ASC")
}

func bulkOdometer(reading int, factor float64) (int, error) {
	// Preview values must be exact integers in both SQLite/Go and JSON/JS.
	const maxSafeInteger = 9007199254740991
	if reading < 0 || uint64(reading) > maxSafeInteger {
		return 0, bulkInvalid("invalid odometer reading")
	}
	result := math.Round(float64(reading) * factor)
	if result < 0 || result > maxSafeInteger || result > float64(int(^uint(0)>>1)) {
		return 0, bulkInvalid("converted odometer is out of range")
	}
	return int(result), nil
}

func bulkFloat(value float32, factor float64) (float32, error) {
	n := float64(value) * factor
	if value < 0 || math.IsNaN(n) || math.IsInf(n, 0) || n > math.MaxFloat32 {
		return 0, bulkInvalid("invalid or out-of-range fuel quantity/price")
	}
	out := float32(n)
	if value > 0 && out == 0 {
		return 0, bulkInvalid("converted fuel quantity/price underflow")
	}
	return out, nil
}

func bulkUnitPreview(tx *gorm.DB, vehicleID, userID string, req models.BulkUnitRequest) (models.BulkUnitPreview, error) {
	p := models.BulkUnitPreview{Rows: make([]models.BulkUnitRow, 0)}
	owned, err := db.VehicleOwnedBy(tx, vehicleID, userID)
	if err != nil {
		return p, err
	}
	if !owned {
		return p, ErrBulkUnitForbidden
	}
	factor, err := bulkFactor(req)
	if err != nil {
		return p, err
	}
	from, until, err := bulkDateBounds(req)
	if err != nil {
		return p, err
	}
	column := "distance_unit"
	if req.Kind == "fuel" {
		column = "fuel_unit"
	}
	var fillups []db.Fillup
	if err := bulkScope(tx, vehicleID, column, *req.FromUnit, from, until).Find(&fillups).Error; err != nil {
		return p, err
	}
	for _, row := range fillups {
		item := models.BulkUnitRow{
			Key: "fillup:" + row.ID, ID: row.ID, Kind: "fillup", Date: row.Date, UpdatedAt: row.UpdatedAt,
			BeforeReading: row.OdoReading, AfterReading: row.OdoReading,
			TotalAmount: row.TotalAmount, Currency: row.Currency,
		}
		if req.Kind == "fuel" {
			item.BeforeQuantity, item.BeforePrice = row.FuelQuantity, row.PerUnitPrice
			item.AfterQuantity, err = bulkFloat(row.FuelQuantity, factor)
			if err == nil {
				item.AfterPrice, err = bulkFloat(row.PerUnitPrice, 1/factor)
			}
		} else {
			item.AfterReading, err = bulkOdometer(row.OdoReading, factor)
		}
		if err != nil {
			return p, fmt.Errorf("fillup %s: %w", row.ID, err)
		}
		p.Rows = append(p.Rows, item)
		p.FillupCount++
	}
	if req.Kind == "odometer" {
		var expenses []db.Expense
		if err := bulkScope(tx, vehicleID, column, *req.FromUnit, from, until).Find(&expenses).Error; err != nil {
			return p, err
		}
		for _, row := range expenses {
			reading, err := bulkOdometer(row.OdoReading, factor)
			if err != nil {
				return p, fmt.Errorf("expense %s: %w", row.ID, err)
			}
			p.Rows = append(p.Rows, models.BulkUnitRow{
				Key: "expense:" + row.ID, ID: row.ID, Kind: "expense", Date: row.Date, UpdatedAt: row.UpdatedAt,
				BeforeReading: row.OdoReading, AfterReading: reading, TotalAmount: row.Amount, Currency: row.Currency,
			})
			p.ExpenseCount++
		}
	}
	sort.Slice(p.Rows, func(i, j int) bool {
		if p.Rows[i].Date.Equal(p.Rows[j].Date) {
			return p.Rows[i].Key < p.Rows[j].Key
		}
		return p.Rows[i].Date.Before(p.Rows[j].Date)
	})
	// The fingerprint includes the exact source selection, principal,
	// original values, computed results and update timestamps. It is not
	// an authorization credential; apply independently rechecks ownership
	// and recomputes the preview within the write transaction.
	raw, err := json.Marshal(struct {
		VehicleID string
		UserID    string
		Request   models.BulkUnitRequest
		Rows      []models.BulkUnitRow
	}{vehicleID, userID, req, p.Rows})
	if err != nil {
		return p, bulkInvalid("a record contains an unrepresentable value")
	}
	sum := sha256.Sum256(raw)
	p.PreviewToken = hex.EncodeToString(sum[:])
	return p, nil
}

func PreviewBulkUnits(vehicleID, userID string, req models.BulkUnitRequest) (models.BulkUnitPreview, error) {
	var p models.BulkUnitPreview
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		p, err = bulkUnitPreview(tx, vehicleID, userID, req)
		return err
	})
	return p, err
}

func ApplyBulkUnits(vehicleID, userID string, req models.BulkUnitApplyRequest) (models.BulkUnitCounts, error) {
	var counts models.BulkUnitCounts
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		p, err := bulkUnitPreview(tx, vehicleID, userID, req.BulkUnitRequest)
		if err != nil {
			return err
		}
		if req.PreviewToken == "" || req.PreviewToken != p.PreviewToken {
			return ErrBulkUnitStale
		}
		if len(req.SelectedKeys) == 0 {
			return bulkInvalid("select at least one previewed record")
		}
		available := make(map[string]models.BulkUnitRow, len(p.Rows))
		for _, row := range p.Rows {
			available[row.Key] = row
		}
		// Validate the entire selection before writing anything. Deleting
		// keys from the map also rejects duplicates.
		selected := make([]models.BulkUnitRow, 0, len(req.SelectedKeys))
		for _, key := range req.SelectedKeys {
			row, ok := available[key]
			if !ok {
				return bulkInvalid("selection contains a duplicate or non-previewed record")
			}
			selected = append(selected, row)
			delete(available, key)
		}
		for _, row := range selected {
			var model any = &db.Fillup{}
			if row.Kind == "expense" {
				model = &db.Expense{}
			}
			column := "distance_unit"
			updates := map[string]any{"distance_unit": *req.ToUnit}
			if req.Kind == "fuel" {
				column = "fuel_unit"
				updates = map[string]any{"fuel_unit": *req.ToUnit}
				if req.Mode == "convert" {
					updates["fuel_quantity"] = row.AfterQuantity
					updates["per_unit_price"] = row.AfterPrice
				}
			} else if req.Mode == "convert" {
				updates["odo_reading"] = row.AfterReading
			}
			// UpdateColumns deliberately preserves historical timestamps
			// and bypasses GORM hooks. No other field is modified.
			res := tx.Model(model).
				Where("id = ? AND vehicle_id = ? AND deleted_at IS NULL", row.ID, vehicleID).
				Where(column+" = ?", *req.FromUnit).UpdateColumns(updates)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrBulkUnitStale
			}
			if row.Kind == "fillup" {
				counts.FillupCount++
			} else {
				counts.ExpenseCount++
			}
		}
		return nil
	})
	if err != nil {
		return models.BulkUnitCounts{}, err
	}
	return counts, nil
}
