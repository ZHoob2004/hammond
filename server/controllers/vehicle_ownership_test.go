package controllers_test

import (
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
)

func TestVehicleDetailOwnership(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	miles, km := h.fixture.MilesVehicle.ID, h.fixture.KmVehicle.ID
	assertOwner := func(token, vehicle string, want bool) {
		t.Helper()
		got := decode[db.Vehicle](t, h.request(t, "GET", "/vehicles/"+vehicle, token, nil, 200))
		if got.ID != vehicle || got.IsOwner != want {
			t.Fatalf("vehicle %s: isOwner = %v, want %v", vehicle, got.IsOwner, want)
		}
	}
	assertOwner(admin, miles, true)
	assertOwner(driver, miles, false)
	assertOwner(driver, km, true)
	assertOwner(admin, km, false) // admin status alone does not grant ownership
	h.request(t, "GET", "/vehicles/"+miles, "", nil, 401)

	// Ownership is computed on every detail request rather than cached.
	h.request(t, "POST", "/vehicles/"+miles+"/users/"+h.fixture.Driver.ID+"/transfer", admin, nil, 200)
	assertOwner(admin, miles, false)
	assertOwner(driver, miles, true)

	// A removed association must never grant ownership even if its old
	// is_owner flag remains set in the database.
	if err := db.DB.Model(&db.UserVehicle{}).
		Where("vehicle_id = ? AND user_id = ?", miles, h.fixture.Driver.ID).
		Update("deleted_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	assertOwner(driver, miles, false)
}
