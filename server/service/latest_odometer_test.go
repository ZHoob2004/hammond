package service_test

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"hammond/db"
	"hammond/service"
	"gorm.io/gorm/clause"
)

func TestLatestOdometerFromBothHistories(t *testing.T) {
	t.Setenv("CONFIG",t.TempDir())
	conn, err := db.Init()
	if err != nil {t.Fatal(err)}
	sqlDB, err := conn.DB()
	if err != nil {t.Fatal(err)}
	t.Cleanup(func(){sqlDB.Close()})
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	vehicle := db.Vehicle{Nickname:"Latest odometer"}
	if err := db.DB.Create(&vehicle).Error; err != nil {t.Fatal(err)}
	start := time.Date(2024,1,15,8,0,0,0,time.UTC)
	check := func(unit db.DistanceUnit,want int) {
		t.Helper()
		got, err := service.GetLatestOdoReadingForVehicle(vehicle.ID,unit)
		if err != nil || got != want {t.Fatalf("unit %d: got %d want %d: %v",unit,got,want,err)}
	}
	addFillup := func(date time.Time, reading int, unit db.DistanceUnit) {
		t.Helper()
		f := db.Fillup{VehicleID:vehicle.ID,Date:date,OdoReading:reading,DistanceUnit:unit}
		if err := db.DB.Omit(clause.Associations).Create(&f).Error; err != nil {t.Fatal(err)}
	}
	addExpense := func(date time.Time, reading int, unit db.DistanceUnit, deleted bool) {
		t.Helper()
		e := db.Expense{VehicleID:vehicle.ID,Date:date,OdoReading:reading,DistanceUnit:unit}
		if deleted {e.DeletedAt=&date}
		if err := db.DB.Omit(clause.Associations).Create(&e).Error; err != nil {t.Fatal(err)}
	}
	check(db.MILES,0)
	addFillup(start,1000,db.MILES)
	check(db.MILES,1000)
	check(db.KILOMETERS,1609)
	addExpense(start.Add(time.Hour),1700,db.KILOMETERS,false)
	check(db.KILOMETERS,1700)
	check(db.MILES,1056)
	addFillup(start.Add(2*time.Hour),1100,db.MILES)
	check(db.MILES,1100)
	addExpense(start.Add(2*time.Hour).In(time.FixedZone("west",-7*3600)),1800,db.KILOMETERS,false)
	check(db.KILOMETERS,1800)
	addExpense(start.Add(3*time.Hour),0,db.MILES,false)
	addExpense(start.Add(4*time.Hour),99999,db.MILES,true)
	check(db.KILOMETERS,1800)
	addFillup(start.Add(5*time.Hour),100,db.MILES)
	check(db.MILES,100)
	if _, err := service.GetLatestOdoReadingForVehicle(vehicle.ID,db.DistanceUnit(99)); err == nil {t.Fatal("invalid requested unit accepted")}
	addFillup(start.Add(6*time.Hour),100,db.DistanceUnit(99))
	if _, err := service.GetLatestOdoReadingForVehicle(vehicle.ID,db.MILES); err == nil {t.Fatal("invalid recorded unit accepted")}
}

func TestCostPerMileIsCurrencyPerPhysicalMile(t *testing.T) {
	t.Setenv("CONFIG",t.TempDir())
	conn, err := db.Init()
	if err != nil {t.Fatal(err)}
	sqlDB, err := conn.DB()
	if err != nil {t.Fatal(err)}
	t.Cleanup(func(){sqlDB.Close()})
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	full := true
	start := time.Date(2024,1,15,8,0,0,0,time.UTC)
	for _, tc := range []struct{
		name string
		first,second int
		firstUnit,secondUnit db.DistanceUnit
		total float32
		want float64
	}{
		{"miles",1000,1300,db.MILES,db.MILES,45,0.15},
		{"km",1000,1500,db.KILOMETERS,db.KILOMETERS,50,0.1609344},
		{"mixed",1000,1800,db.MILES,db.KILOMETERS,30,30/((1800-1609.344)/1.609344)},
		{"zero cost",1000,1300,db.MILES,db.MILES,0,0},
		{"zero distance",1000,1000,db.MILES,db.MILES,40,0},
		{"overflow",1000,1001,db.KILOMETERS,db.KILOMETERS,math.MaxFloat32,0},
	}{
		t.Run(tc.name,func(t *testing.T){
			vehicle:=db.Vehicle{Nickname:tc.name}
			if err:=db.DB.Create(&vehicle).Error;err!=nil{t.Fatal(err)}
			rows:=[]db.Fillup{
				{VehicleID:vehicle.ID,Date:start,OdoReading:tc.first,DistanceUnit:tc.firstUnit,FuelUnit:db.US_GALLON,FuelQuantity:10,IsTankFull:&full},
				{VehicleID:vehicle.ID,Date:start.Add(time.Hour),OdoReading:tc.second,DistanceUnit:tc.secondUnit,FuelUnit:db.US_GALLON,FuelQuantity:10,IsTankFull:&full,TotalAmount:tc.total,Currency:"CAD"},
			}
			if err:=db.DB.Omit(clause.Associations).Create(&rows).Error;err!=nil{t.Fatal(err)}
			for _, option := range []string{"mpg","km_litre","litre_100km"} {
				report,err:=service.GetMileageByVehicleId(vehicle.ID,start.Add(-time.Hour),option)
				if err!=nil||len(report)!=1{t.Fatalf("report: %v %v",report,err)}
				if math.Abs(float64(report[0].CostPerMile)-tc.want)>1e-5||report[0].Currency!="CAD"{t.Fatalf("%s: got %+v want %f CAD/mi",option,report[0],tc.want)}
				if _,err:=json.Marshal(report);err!=nil{t.Fatal(err)}
			}
		})
	}
}
