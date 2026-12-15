package service_test

import (
	"math"
	"testing"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/service"
	"gorm.io/gorm/clause"
)

func TestFullToFullIntervals(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ sqlDB.Close() })
	if err := db.Migrate(); err != nil { t.Fatal(err) }

	full, partial, missed := true, false, true
	start := time.Date(2024,1,1,8,0,0,0,time.UTC)
	type entry struct {
		odo int
		unit db.DistanceUnit
		qty float32
		fuel db.FuelUnit
		full, missed *bool
		amount float32
		currency string
	}
	gallon := func(odo int, qty float32, tank *bool, skip *bool) entry {
		return entry{odo,db.MILES,qty,db.US_GALLON,tank,skip,qty*4,"USD"}
	}
	cases := []struct {
		name string
		rows []entry
		mpg, cost []float64 // oldest to newest, excluding initial baseline
	}{
		{"one partial",[]entry{gallon(10000,10,&full,nil),gallon(10150,5,&partial,nil),gallon(10300,10,&full,nil)},[]float64{0,20},[]float64{0,0.2}},
		{"multiple partials",[]entry{gallon(10000,10,&full,nil),gallon(10100,3,&partial,nil),gallon(10200,2,&partial,nil),gallon(10400,15,&full,nil)},[]float64{0,0,20},[]float64{0,0,0.2}},
		{"no baseline",[]entry{gallon(10000,5,&partial,nil),gallon(10100,10,&full,nil),gallon(10400,10,&full,nil)},[]float64{0,30},[]float64{0,4.0/30}},
		{"missed partial",[]entry{gallon(10000,10,&full,nil),gallon(10150,5,&partial,&missed),gallon(10300,10,&full,nil),gallon(10600,10,&full,nil)},[]float64{0,0,30},[]float64{0,0,4.0/30}},
		{"missed full resets",[]entry{gallon(10000,10,&full,nil),gallon(10300,10,&full,&missed),gallon(10600,10,&full,nil)},[]float64{0,30},[]float64{0,4.0/30}},
		{"unknown tank state",[]entry{gallon(10000,10,&full,nil),gallon(10100,5,nil,nil),gallon(10300,10,&full,nil),gallon(10600,10,&full,nil)},[]float64{0,0,30},[]float64{0,0,4.0/30}},
		{"odometer reset",[]entry{gallon(10000,10,&full,nil),gallon(100,10,&full,nil),gallon(400,10,&full,nil)},[]float64{0,30},[]float64{0,4.0/30}},
		{"invalid partial volume",[]entry{gallon(10000,10,&full,nil),gallon(10150,0,&partial,nil),gallon(10300,10,&full,nil)},[]float64{0,0},[]float64{0,40.0/300}},
		{"mixed units",[]entry{gallon(1000,10,&full,nil),{1700,db.KILOMETERS,10,db.LITRE,&partial,nil,12,"USD"},{1300,db.MILES,2,db.GALLON,&full,nil,10,"USD"}},[]float64{0,300/((10+2*common.LitresPerImperialGallon)/common.LitresPerUSGallon)},[]float64{0,22.0/300}},
		{"unknown partial currency",[]entry{gallon(10000,10,&full,nil),{10150,db.MILES,5,db.US_GALLON,&partial,nil,20,""},gallon(10300,10,&full,nil)},[]float64{0,20},[]float64{0,0}},
		{"mixed currency",[]entry{gallon(10000,10,&full,nil),{10150,db.MILES,5,db.US_GALLON,&partial,nil,20,"CAD"},gallon(10300,10,&full,nil)},[]float64{0,20},[]float64{0,0}},
	}
	for _, tc := range cases {
		t.Run(tc.name,func(t *testing.T){
			v := db.Vehicle{Nickname:tc.name}
			if err := db.DB.Create(&v).Error; err != nil { t.Fatal(err) }
			// Insert in reverse order to exercise chronology instead of insertion order.
			for i:=len(tc.rows)-1;i>=0;i-- {
				e:=tc.rows[i]
				row:=db.Fillup{VehicleID:v.ID, Date:start.Add(time.Duration(i)*time.Hour), OdoReading:e.odo, DistanceUnit:e.unit, FuelQuantity:e.qty,FuelUnit:e.fuel,IsTankFull:e.full,HasMissedFillup:e.missed,TotalAmount:e.amount,Currency:e.currency}
				if err:=db.DB.Omit(clause.Associations).Create(&row).Error;err!=nil{t.Fatal(err)}
			}
			for _, option := range []string{"mpg","km_litre","litre_100km"} {
				report,err:=service.GetMileageByVehicleId(v.ID,start.Add(time.Hour),option)
				if err!=nil||len(report)!=len(tc.mpg){t.Fatalf("report: %+v %v",report,err)}
				for i,mpg:=range tc.mpg{
					want:=mpg
					if mpg>0 && option=="km_litre"{want=mpg*common.KmPerMile/common.LitresPerUSGallon}
					if mpg>0 && option=="litre_100km"{want=100*common.LitresPerUSGallon/(mpg*common.KmPerMile)}
					got:=report[len(report)-1-i]
					if math.Abs(float64(got.Mileage)-want)>1e-4||math.Abs(float64(got.CostPerMile)-tc.cost[i])>1e-5 {t.Fatalf("%s observation %d: %+v want %f, cost %f",option,i,got,want,tc.cost[i])}
					if got.OdoReading!=tc.rows[i+1].odo || got.FuelQuantity!=tc.rows[i+1].qty {t.Fatalf("original metadata changed: %+v",got)}
				}
			}
			// Include only the closing observation, using the earlier full tank.
			last:=start.Add(time.Duration(len(tc.rows)-1)*time.Hour)
			report,err:=service.GetMileageByVehicleId(v.ID,last,"mpg")
			if err!=nil||len(report)!=1||math.Abs(float64(report[0].Mileage)-tc.mpg[len(tc.mpg)-1])>1e-4 {t.Fatalf("filtered report: %+v %v",report,err)}
		})
	}
}
