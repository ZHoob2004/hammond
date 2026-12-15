package service

import (
	"fmt"
	"math"
	"sort"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/models"
)

func odometerKM(reading db.Fillup) float64 {
	switch reading.DistanceUnit {
	case db.MILES:
		return float64(reading.OdoReading) * common.KmPerMile
	case db.KILOMETERS:
		return float64(reading.OdoReading)
	default:
		return math.NaN()
	}
}

func fuelLitres(reading db.Fillup) (float64, bool) {
	qty := float64(reading.FuelQuantity)
	switch reading.FuelUnit {
	case db.LITRE:
		return qty, true
	case db.US_GALLON:
		return qty * common.LitresPerUSGallon, true
	case db.GALLON:
		return qty * common.LitresPerImperialGallon, true
	default:
		// A volume-based fuel economy is undefined for kWh, kg, minutes, etc.
		return 0, false
	}
}

func positiveFinite(n float64) bool {
	return n > 0 && !math.IsInf(n, 0) && !math.IsNaN(n)
}

// Report fields use float32 in the existing API. Keep undefined or
// unrepresentable results at zero rather than emitting invalid JSON.
func finiteMileage(value float64) float32 {
	if !positiveFinite(value) || value > math.MaxFloat32 {
		return 0
	}
	return float32(value)
}

// Calculate complete full-to-full intervals in chronological order. Read
// the history before the selected period too: a full tank outside the range
// can establish the baseline for an observation inside it.
func GetMileageByVehicleId(vehicleId string, since time.Time, mileageOption string) ([]models.MileageModel, error) {
	var fillups []db.Fillup
	if err := db.DB.Where("vehicle_id = ? AND deleted_at IS NULL", vehicleId).Find(&fillups).Error; err != nil {
		return nil, err
	}
	return calculateMileage(fillups, since, mileageOption)
}

// calculateMileage is the shared, read-only interval engine for the chart,
// all-time summary and draft preview. Sorting is performed on a copy.
func calculateMileage(rows []db.Fillup, since time.Time, mileageOption string) ([]models.MileageModel, error) {
	fillups := append([]db.Fillup(nil), rows...)
	for _, reading := range fillups {
		if math.IsNaN(odometerKM(reading)) || reading.OdoReading < 0 {
			return nil, fmt.Errorf("invalid odometer reading or distance unit in fillup %s", reading.ID)
		}
	}
	sort.SliceStable(fillups, func(i, j int) bool {
		a, b := fillups[i], fillups[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		if odometerKM(a) != odometerKM(b) {
			return odometerKM(a) < odometerKM(b)
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})

	mileages := make([]models.MileageModel, 0)
	var anchor, previous, litres, totalCost float64
	var haveAnchor, fuelValid, costValid, currencySet bool
	var currency string
	for i, current := range fillups {
		reading := odometerKM(current)
		full := current.IsTankFull != nil && *current.IsTankFull
		missed := current.HasMissedFillup != nil && *current.HasMissedFillup
		// A missed fillup, unknown tank state, or decreasing odometer
		// breaks the current interval. A subsequent full tank can establish
		// a new baseline, including the full fillup carrying a missed flag.
		if missed || current.IsTankFull == nil || (i > 0 && reading < previous) {
			haveAnchor = false
		}
		previous = reading

		mileage := models.MileageModel{
			FillupID: current.ID,
			Date: current.Date, VehicleID: current.VehicleID,
			FuelUnit: current.FuelUnit, FuelQuantity: current.FuelQuantity,
			PerUnitPrice: current.PerUnitPrice, Currency: current.Currency,
			DistanceUnit: current.DistanceUnit, OdoReading: current.OdoReading,
		}
		if haveAnchor {
			quantity, volume := fuelLitres(current)
			fuelValid = fuelValid && volume && positiveFinite(quantity)
			if fuelValid {
				litres += quantity
			}
			amount := float64(current.TotalAmount)
			costValid = costValid && amount >= 0 && !math.IsNaN(amount) && !math.IsInf(amount, 0)
			if !currencySet {
				currency, currencySet = current.Currency, true
			}
			if current.Currency != currency {
				costValid = false
			}
			if costValid {
				totalCost += amount
			}
			distanceKM := reading - anchor
			if full && positiveFinite(distanceKM) {
				if costValid {
					mileage.CostPerMile = finiteMileage(totalCost / (distanceKM / common.KmPerMile))
				}
				if fuelValid && positiveFinite(litres) {
					mileage.IntervalDistanceKM = distanceKM
					mileage.IntervalFuelLitres = litres
					switch mileageOption {
					case "litre_100km":
						mileage.Mileage = finiteMileage(100 * litres / distanceKM)
					case "km_litre":
						mileage.Mileage = finiteMileage(distanceKM / litres)
					case "mpg", "":
						mileage.Mileage = finiteMileage((distanceKM / common.KmPerMile) / (litres / common.LitresPerUSGallon))
					}
				}
			}
		}
		if full {
			anchor, haveAnchor = reading, true
			litres, totalCost = 0, 0
			fuelValid, costValid = true, true
			currency, currencySet = "", false
		}
		// Preserve the per-fillup response metadata and legacy zero sentinel
		// for undefined economy (the chart displays it as a gap).
		if i > 0 && !current.Date.Before(since) {
			mileages = append(mileages, mileage)
		}
	}
	// Preserve the existing newest-first API ordering.
	for i, j := 0, len(mileages)-1; i < j; i, j = i+1, j-1 {
		mileages[i], mileages[j] = mileages[j], mileages[i]
	}
	return mileages, nil
}
