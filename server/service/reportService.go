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

func GetMileageByVehicleId(vehicleId string, since time.Time, mileageOption string) ([]models.MileageModel, error) {
	data, err := db.GetFillupsByVehicleIdSince(vehicleId, since)
	if err != nil {
		return nil, err
	}

	fillups := append([]db.Fillup(nil), (*data)...)
	for _, reading := range fillups {
		if math.IsNaN(odometerKM(reading)) || reading.OdoReading < 0 {
			return nil, fmt.Errorf("invalid odometer reading or distance unit in fillup %s", reading.ID)
		}
	}
	sort.SliceStable(fillups, func(i, j int) bool {
		a, b := odometerKM(fillups[i]), odometerKM(fillups[j])
		if a != b {
			return a > b
		}
		if !fillups[i].Date.Equal(fillups[j].Date) {
			return fillups[i].Date.After(fillups[j].Date)
		}
		if !fillups[i].CreatedAt.Equal(fillups[j].CreatedAt) {
			return fillups[i].CreatedAt.After(fillups[j].CreatedAt)
		}
		return fillups[i].ID > fillups[j].ID
	})

	mileages := make([]models.MileageModel, 0)
	for i := 0; i+1 < len(fillups); i++ {
		current, previous := fillups[i], fillups[i+1]
		mileage := models.MileageModel{
			Date: current.Date,
			VehicleID: current.VehicleID,
			FuelUnit: current.FuelUnit,
			FuelQuantity: current.FuelQuantity,
			PerUnitPrice: current.PerUnitPrice,
			OdoReading: current.OdoReading,
			Currency: current.Currency,
			DistanceUnit: current.DistanceUnit,
		}

		if current.IsTankFull != nil && *current.IsTankFull &&
			(current.HasMissedFillup == nil || !*current.HasMissedFillup) {
			distanceKM := odometerKM(current) - odometerKM(previous)
			litres, volume := fuelLitres(current)
			if positiveFinite(distanceKM) {
				if positiveFinite(float64(current.TotalAmount)) {
					cost := float64(current.TotalAmount) / (distanceKM / common.KmPerMile)
					if positiveFinite(cost) && cost <= math.MaxFloat32 {
						mileage.CostPerMile = float32(cost)
					}
				}
				if volume && positiveFinite(litres) {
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
		mileages = append(mileages, mileage)
	}
	return mileages, nil
}
