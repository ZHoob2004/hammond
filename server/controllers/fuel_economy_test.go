package controllers_test

import (
	"math"
	"testing"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"
)

func TestFuelEconomySummaryAndDraftPreview(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	vehicle := h.fixture.MilesVehicle.ID
	path := "/vehicles/" + vehicle
	endpoint := path + "/fuel-economy"
	read := func(token string) models.FuelEconomyTotals {
		t.Helper()
		return decode[models.FuelEconomyTotals](t, h.request(t, "GET", endpoint, token, nil, 200))
	}
	assertTotals := func(got models.FuelEconomyTotals, intervals int, miles, gallons float64) {
		t.Helper()
		if got.Intervals != intervals || math.Abs(got.DistanceKM-miles*common.KmPerMile) > 1e-7 ||
			math.Abs(got.FuelLitres-gallons*common.LitresPerUSGallon) > 1e-5 {
			t.Fatalf("got %+v; want %d intervals, %.3f mi, %.3f gal", got, intervals, miles, gallons)
		}
	}
	// Fixture: 10000 full, 10150 partial (5 gal), 10300 full
	// (10 gal), 10600 full with missed flag. Only the first interval
	// contributes; the missed full is the new baseline.
	assertTotals(read(admin), 1, 300, 15)
	assertTotals(read(driver), 1, 300, 15)
	h.request(t, "GET", endpoint, "", nil, 401)
	h.request(t, "GET", "/vehicles/"+h.fixture.KmVehicle.ID+"/fuel-economy", admin, nil, 403)

	miles, gallons := db.MILES, db.US_GALLON
	draft := models.FuelEconomyDraft{
		Date: time.Date(2024, 1, 20, 8, 0, 0, 0, time.UTC),
		OdoReading: 10900, DistanceUnit: &miles, FuelQuantity: 5, FuelUnit: &gallons,
		IsTankFull: true,
	}
	preview := func(d models.FuelEconomyDraft) models.FuelEconomyTotals {
		t.Helper()
		return decode[models.FuelEconomyTotals](t, h.request(t, "POST", endpoint+"/preview", admin, d, 200))
	}
	assertTotals(preview(draft), 1, 300, 5)
	assertTotals(read(admin), 1, 300, 15) // preview never saves
	h.request(t, "POST", "/vehicles/"+h.fixture.KmVehicle.ID+"/fuel-economy/preview", admin, draft, 403)
	bad := draft
	bad.IsTankFull = false
	assertTotals(preview(bad), 0, 0, 0)
	bad = draft
	bad.HasMissedFillup = true
	assertTotals(preview(bad), 0, 0, 0)
	bad = draft
	bad.OdoReading = 100
	assertTotals(preview(bad), 0, 0, 0)
	bad = draft
	bad.Date = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	assertTotals(preview(bad), 0, 0, 0)
	bad = draft
	bad.FuelUnit = nil
	h.request(t, "POST", endpoint+"/preview", admin, bad, 422)
	bad = draft
	bad.FuelQuantity = 0
	h.request(t, "POST", endpoint+"/preview", admin, bad, 422)
	bad = draft
	kg := db.KILOGRAM
	bad.FuelUnit = &kg
	h.request(t, "POST", endpoint+"/preview", admin, bad, 422)
	bad = draft
	bad.FillupID = "not-in-this-vehicle"
	h.request(t, "POST", endpoint+"/preview", admin, bad, 422)
	h.send(t, "POST", endpoint+"/preview", admin, "application/json", []byte("{"), 422)

	// Editing a historical full fill must replace, not duplicate, that
	// record. Subsequent fillups cannot serve as the prior baseline.
	history := decode[[]db.Fillup](t, h.request(t, "GET", path+"/fillups", admin, nil, 200))
	for _, row := range history {
		if row.OdoReading == 10300 {
			edit := draft
			edit.FillupID, edit.Date, edit.OdoReading, edit.FuelQuantity = row.ID, row.Date, row.OdoReading, 15
			assertTotals(preview(edit), 1, 300, 20)
		}
	}
	// Save the 60 MPG interval with a partial fill in litres followed by
	// a full fill in US gallons. The all-time average is 30 MPG, not 40.
	partial := map[string]any{
		"vehicleId": vehicle, "userId": h.fixture.Admin.ID, "date": "2024-01-19T08:00:00Z",
		"odoReading": 10700, "distanceUnit": 0, "fuelUnit": 0,
		"fuelQuantity": 2*common.LitresPerUSGallon, "perUnitPrice": 1, "totalAmount": 8, "isTankFull": false,
	}
	h.request(t, "POST", path+"/fillups", admin, partial, 201)
	draft.FuelQuantity = 3
	assertTotals(preview(draft), 1, 300, 5)
	// The draft odometer can be in kilometres even when the baseline is miles.
	km := db.KILOMETERS
	mixed := draft
	mixed.DistanceUnit, mixed.OdoReading = &km, int(math.Round(10900*common.KmPerMile))
	got := preview(mixed)
	if got.Intervals != 1 || math.Abs(got.DistanceKM-(float64(mixed.OdoReading)-10600*common.KmPerMile)) > 1e-7 {
		t.Fatalf("mixed distance preview: %+v", got)
	}
	saved := map[string]any{
		"vehicleId": vehicle, "userId": h.fixture.Admin.ID, "date": draft.Date.Format(time.RFC3339),
		"odoReading": draft.OdoReading, "distanceUnit": 0, "fuelUnit": 2,
		"fuelQuantity": draft.FuelQuantity, "perUnitPrice": 4, "totalAmount": 12, "isTankFull": true,
	}
	h.request(t, "POST", path+"/fillups", admin, saved, 201)
	total := read(admin)
	assertTotals(total, 2, 600, 20)
	mpg := total.DistanceKM / common.KmPerMile / (total.FuelLitres / common.LitresPerUSGallon)
	if math.Abs(mpg-30) > 1e-5 {
		t.Fatalf("incorrect weighted average: %v", mpg)
	}
	if err := db.SetDisabledStatusForUser(h.fixture.Driver.ID, true); err != nil {
		t.Fatal(err)
	}
	// Disabling the account now revokes its session at the auth middleware.
	h.request(t, "GET", endpoint, driver, nil, 401)
}
