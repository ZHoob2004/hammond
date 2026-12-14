package controllers_test

import (
	"math"
	"testing"

	"hammond/internal/testfixture"
	"hammond/models"
)

func TestPartialFillupReportWithSameDayRecords(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	path := "/vehicles/" + h.fixture.MilesVehicle.ID + "/mileage?since=2024-01-15T13%3A00%3A00Z&mileageOption=mpg"
	report := decode[[]models.MileageModel](t, h.request(t, "GET", path, token, nil, 200))
	// The partial and closing fillup have exactly the same timestamp.
	// The initial full tank is before the requested report period.
	if len(report) != 3 || report[0].OdoReading != 10600 || report[0].Mileage != 0 ||
		report[1].OdoReading != 10300 || math.Abs(float64(report[1].Mileage)-20) > 0.0001 ||
		report[2].OdoReading != 10150 || report[2].Mileage != 0 {
		t.Fatalf("unexpected full-to-full interval: %+v", report)
	}
}
