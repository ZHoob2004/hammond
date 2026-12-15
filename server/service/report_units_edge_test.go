package service_test

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/service"
	"gorm.io/gorm/clause"
)

func TestMileageConversionsAndInvalidVolumes(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ sqlDB.Close() })
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	full := true
	start := time.Date(2024, 2, 1, 8, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		unit db.FuelUnit
		quantity float32
		litres float64
	}{
		{"US gallon", db.US_GALLON, 10, 37.85411784},
		{"imperial gallon", db.GALLON, 10, 45.4609},
		{"litre", db.LITRE, 40, 40},
		{"zero fuel", db.US_GALLON, 0, 0},
		{"negative fuel", db.LITRE, -1, 0},
		{"kilogram", db.KILOGRAM, 10, 0},
		{"kWh", db.KILOWATT_HOUR, 10, 0},
		{"minutes", db.MINUTE, 10, 0},
		{"unknown fuel enum", db.FuelUnit(99), 10, 0},
		{"subnormal quantity", db.LITRE, math.SmallestNonzeroFloat32, float64(math.SmallestNonzeroFloat32)},
	}
	// Exercise both directions of mixed-unit conversion with the *same*
	// recorded physical interval independently of the fuel unit.
	for _, tc := range cases {
		t.Run(tc.name,func(t *testing.T){
			vehicle := db.Vehicle{Nickname:tc.name}
			if err := db.DB.Create(&vehicle).Error; err != nil { t.Fatal(err) }
			rows := []db.Fillup{
				{VehicleID:vehicle.ID, Date:start, OdoReading:1600, DistanceUnit:db.KILOMETERS, FuelUnit:db.US_GALLON, FuelQuantity:10, IsTankFull:&full, Currency:"USD", TotalAmount:30},
				{VehicleID:vehicle.ID, Date:start.Add(time.Hour), OdoReading:1200, DistanceUnit:db.MILES, FuelUnit:tc.unit, FuelQuantity:tc.quantity, IsTankFull:&full, Currency:"USD", TotalAmount:40},
			}
			if err := db.DB.Omit(clause.Associations).Create(&rows).Error; err != nil { t.Fatal(err) }
			distance := 1200*common.KmPerMile-1600
			for _, option := range []string{"mpg","km_litre","litre_100km",""} {
				result, err := service.GetMileageByVehicleId(vehicle.ID,start.Add(-time.Hour),option)
				if err != nil || len(result) != 1 { t.Fatalf("report: %v %v",result,err) }
				got := result[0]
				want := 0.0
				if tc.litres > 0 {
					switch option {
					case "mpg","": want = (distance/common.KmPerMile)/(tc.litres/common.LitresPerUSGallon)
					case "km_litre": want = distance/tc.litres
					case "litre_100km": want = 100*tc.litres/distance
					}
					if want > math.MaxFloat32 { want = 0 }
				}
				// Compare at the precision of the existing report wire format.
				if math.Abs(float64(got.Mileage)-float64(float32(want))) > 0.0001 {
					t.Fatalf("%s: got %v want %v",option,got.Mileage,want)
				}
				if got.FuelUnit != tc.unit || got.FuelQuantity != tc.quantity || got.DistanceUnit != db.MILES || got.OdoReading != 1200 {
					t.Fatalf("report altered stored units or values: %+v",got)
				}
				if _, err := json.Marshal(result); err != nil { t.Fatalf("invalid JSON: %v",err) }
			}
			actual, err := db.GetFillupById(rows[1].ID)
			if err != nil || actual.FuelUnit != tc.unit || actual.FuelQuantity != tc.quantity || actual.OdoReading != 1200 || actual.DistanceUnit != db.MILES {
				t.Fatalf("stored record changed: %+v %v",actual,err)
			}
		})
	}
}

func TestMileageRejectsInvalidDistanceUnits(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){sqlDB.Close()})
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	full := true
	start := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{unit db.DistanceUnit; reading int}{
		{db.DistanceUnit(99),1000},{db.MILES,-100},
	} {
		vehicle := db.Vehicle{Nickname:"Invalid distance"}
		if err := db.DB.Create(&vehicle).Error; err != nil { t.Fatal(err) }
		row := db.Fillup{VehicleID:vehicle.ID,Date:start, OdoReading:tc.reading, DistanceUnit:tc.unit,FuelUnit:db.US_GALLON,FuelQuantity:10,IsTankFull:&full}
		if err := db.DB.Omit(clause.Associations).Create(&row).Error; err != nil { t.Fatal(err) }
		if _, err := service.GetMileageByVehicleId(vehicle.ID,start.Add(-time.Hour),"mpg"); err == nil { t.Fatal("invalid odometer silently accepted") }
	}
}
