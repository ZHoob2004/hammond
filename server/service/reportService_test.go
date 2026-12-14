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

func TestMileageUnitCombinations(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ sqlDB.Close() })
	db.Migrate()
	full := true
	start := time.Date(2024, 1, 15, 8, 0, 0, 0, time.UTC)

	// Exactly 1000 miles = 1609.344 km; use an integer kilometre
	// reading and derive expected distance from the recorded value.
	cases := []struct {
		name string
		first, second int
		firstUnit, secondUnit db.DistanceUnit
		fuel db.FuelUnit
		quantity float32
		distanceKM, litres float64
	}{
		{"miles and US gallons",1000,1300,db.MILES,db.MILES,db.US_GALLON,10,300*common.KmPerMile,10*common.LitresPerUSGallon},
		{"miles and litres",1000,1300,db.MILES,db.MILES,db.LITRE,40,300*common.KmPerMile,40},
		{"kilometres and US gallons",1000,1500,db.KILOMETERS,db.KILOMETERS,db.US_GALLON,10,500,10*common.LitresPerUSGallon},
		{"kilometres and litres",1000,1500,db.KILOMETERS,db.KILOMETERS,db.LITRE,40,500,40},
		{"imperial gallons",1000,1300,db.MILES,db.MILES,db.GALLON,10,300*common.KmPerMile,10*common.LitresPerImperialGallon},
		{"mixed odometers",1000,1800,db.MILES,db.KILOMETERS,db.US_GALLON,10,1800-1000*common.KmPerMile,10*common.LitresPerUSGallon},
		{"mixed odometers reverse numeric order",1600,1200,db.KILOMETERS,db.MILES,db.US_GALLON,10,1200*common.KmPerMile-1600,10*common.LitresPerUSGallon},
		{"zero fuel",1000,1300,db.MILES,db.MILES,db.US_GALLON,0,300*common.KmPerMile,0},
		{"zero distance",1000,1000,db.MILES,db.MILES,db.US_GALLON,10,0,10*common.LitresPerUSGallon},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := db.Vehicle{Nickname:tc.name}
			if err := db.DB.Create(&v).Error; err != nil { t.Fatal(err) }
			rows := []db.Fillup{
				{VehicleID:v.ID,Date:start,OdoReading:tc.first,DistanceUnit:tc.firstUnit,FuelUnit:db.US_GALLON,FuelQuantity:10,IsTankFull:&full,Currency:"USD",TotalAmount:30},
				{VehicleID:v.ID,Date:start.Add(time.Hour),OdoReading:tc.second,DistanceUnit:tc.secondUnit,FuelUnit:tc.fuel,FuelQuantity:tc.quantity,IsTankFull:&full,Currency:"USD",TotalAmount:30},
			}
			if err := db.DB.Omit(clause.Associations).Create(&rows).Error; err != nil { t.Fatal(err) }
			for _, option := range []string{"mpg","km_litre","litre_100km"} {
				t.Run(option,func(t *testing.T){
					results, err := service.GetMileageByVehicleId(v.ID,start.Add(-time.Hour),option)
					if err != nil { t.Fatal(err) }
					if len(results)!=1 || results[0].OdoReading != tc.second || results[0].DistanceUnit != tc.secondUnit {
						t.Fatalf("unexpected report ordering/data: %+v",results)
					}
					want, cost := 0.0, 0.0
					if tc.distanceKM > 0 {
						cost = 30 / (tc.distanceKM/common.KmPerMile)
						if tc.litres > 0 {
							switch option {
							case "mpg": want = (tc.distanceKM/common.KmPerMile)/(tc.litres/common.LitresPerUSGallon)
							case "km_litre": want = tc.distanceKM/tc.litres
							case "litre_100km": want = 100*tc.litres/tc.distanceKM
							}
						}
					}
					if math.Abs(float64(results[0].Mileage)-want)>0.0001 || math.Abs(float64(results[0].CostPerMile)-cost)>0.0001 {
						t.Fatalf("got %+v, want mileage=%v, cost per mile=%v",results[0],want,cost)
					}
					if _, err := json.Marshal(results); err != nil { t.Fatal(err) }
				})
			}
		})
	}
}
