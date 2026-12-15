package db_test

import (
	"testing"

	"hammond/db"
)

func TestVehicleDistanceUnitLegacyMigration(t *testing.T) {
	t.Setenv("CONFIG",t.TempDir())
	conn,err:=db.Init()
	if err!=nil{t.Fatal(err)}
	sqlDB,err:=conn.DB()
	if err!=nil{t.Fatal(err)}
	t.Cleanup(func(){sqlDB.Close()})
	if err:=conn.Exec("CREATE TABLE vehicles (id text, nickname text, vin text)").Error;err!=nil{t.Fatal(err)}
	if err:=conn.Exec("INSERT INTO vehicles (id,nickname,vin) VALUES ('legacy','Legacy car','')").Error;err!=nil{t.Fatal(err)}
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	var vehicle db.Vehicle
	if err:=conn.Where("id = ?","legacy").First(&vehicle).Error;err!=nil{t.Fatal(err)}
	if vehicle.DistanceUnit!=nil{t.Fatal("migration inferred a vehicle unit")}
	if err:=conn.Model(&db.Vehicle{}).Where("id = ?","legacy").Update("distance_unit",0).Error;err!=nil{t.Fatal(err)}
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	if err:=conn.Where("id = ?","legacy").First(&vehicle).Error;err!=nil{t.Fatal(err)}
	if vehicle.DistanceUnit==nil || *vehicle.DistanceUnit!=db.MILES{t.Fatal("migration reset explicit miles")}
}
