package controllers_test

import (
	"testing"

	"hammond/db"
	"hammond/internal/testfixture"
)

func TestFuelEconomyPreference(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	me := func(token string) db.User {
		return decode[db.User](t, h.request(t,"GET","/me",token,nil,200))
	}
	if me(admin).FuelEconomyFormat!="litre_100km" || me(driver).FuelEconomyFormat!="litre_100km" { t.Fatal("default differs from legacy behavior") }
	settings:=map[string]any{"currency":"USD","distanceUnit":0,"dateFormat":"MM/dd/yyyy"}
	for _, format:=range []string{"mpg","km_litre","litre_100km","mpg"} {
		settings["fuelEconomyFormat"]=format
		h.request(t,"POST","/me/settings",admin,settings,200)
		if me(admin).FuelEconomyFormat!=format || me(driver).FuelEconomyFormat!="litre_100km" { t.Fatal("preference not isolated") }
	}
	delete(settings,"fuelEconomyFormat")
	h.request(t,"POST","/me/settings",admin,settings,200)
	if me(admin).FuelEconomyFormat!="mpg" { t.Fatal("legacy client reset preference") }
	for _, invalid:=range []any{"","MPG","bogus",123} {
		settings["fuelEconomyFormat"]=invalid
		h.request(t,"POST","/me/settings",admin,settings,422)
		if me(admin).FuelEconomyFormat!="mpg" { t.Fatal("invalid update persisted") }
	}
	// A new login and a repeated schema migration preserve the stored setting.
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	admin=h.login(t,testfixture.AdminEmail,testfixture.Password).Token
	if me(admin).FuelEconomyFormat!="mpg" { t.Fatal("preference not persistent") }
}
