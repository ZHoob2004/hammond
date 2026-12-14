package db_test

import (
	"encoding/json"
	"testing"

	"hammond/db"
)

func TestFuelEconomyLegacyMigration(t *testing.T) {
	t.Setenv("CONFIG",t.TempDir())
	conn,err:=db.Init()
	if err!=nil {t.Fatal(err)}
	sqlDB,err:=conn.DB()
	if err!=nil {t.Fatal(err)}
	t.Cleanup(func(){sqlDB.Close()})
	if err:=conn.Exec("CREATE TABLE users (id text, email text, currency text, distance_unit integer, date_format text)").Error;err!=nil{t.Fatal(err)}
	if err:=conn.Exec("INSERT INTO users (id,email,currency,distance_unit,date_format) VALUES ('legacy','legacy@example.test','USD',0,'MM/dd/yyyy')").Error;err!=nil{t.Fatal(err)}
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	var user db.User
	if err:=conn.Where("id = ?","legacy").First(&user).Error;err!=nil{t.Fatal(err)}
	if user.FuelEconomyFormat!="litre_100km" || user.DistanceUnit!=db.MILES {t.Fatalf("legacy migration: %+v",user)}
	if err:=conn.Model(&user).Where("id = ?","legacy").Update("fuel_economy_format","mpg").Error;err!=nil{t.Fatal(err)}
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	if err:=conn.Where("id = ?","legacy").First(&user).Error;err!=nil{t.Fatal(err)}
	if user.FuelEconomyFormat!="mpg"{t.Fatal("migration reset preference")}
	user.FuelEconomyFormat=""
	raw,err:=json.Marshal(&user)
	if err!=nil{t.Fatal(err)}
	var result db.User
	if err:=json.Unmarshal(raw,&result);err!=nil||result.FuelEconomyFormat!="litre_100km"{t.Fatalf("fallback: %s %v",raw,err)}
}
