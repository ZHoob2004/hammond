package controllers_test

import (
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
)

func TestMobileEntryNumericEdits(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	path := "/vehicles/" + h.fixture.MilesVehicle.ID
	date := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)

	fillup := map[string]any{
		"vehicleId": h.fixture.MilesVehicle.ID, "userId": h.fixture.Admin.ID, "date": date,
		"odoReading": 12345, "distanceUnit": 1, "fuelUnit": 2, "fuelQuantity": 12.3456,
		"perUnitPrice": 3.259, "totalAmount": 40.23, "isTankFull": true,
	}
	created := decode[db.Fillup](t, h.request(t, "POST", path+"/fillups", token, fillup, 201))
	fillup["fuelUnit"] = 0
	fillup["distanceUnit"] = 0
	fillup["totalAmount"] = 40.25
	h.request(t, "PUT", path+"/fillups/"+created.ID, token, fillup, 200)
	got := decode[db.Fillup](t, h.request(t, "GET", path+"/fillups/"+created.ID, token, nil, 200))
	if got.FuelUnit != db.LITRE || got.DistanceUnit != db.MILES || got.OdoReading != 12345 ||
		got.FuelQuantity != float32(12.3456) || got.PerUnitPrice != float32(3.259) || got.TotalAmount != float32(40.25) {
		t.Fatalf("numeric edit did not round-trip: %+v", got)
	}

	expense := map[string]any{
		"vehicleId": h.fixture.MilesVehicle.ID, "userId": h.fixture.Admin.ID, "date": date,
		"odoReading": 12345, "distanceUnit": 1, "amount": 12.3456, "expenseType": "Mobile test",
	}
	createdExpense := decode[db.Expense](t, h.request(t, "POST", path+"/expenses", token, expense, 201))
	expense["amount"], expense["odoReading"], expense["distanceUnit"] = 0, 0, 0
	h.request(t, "PUT", path+"/expenses/"+createdExpense.ID, token, expense, 200)
	gotExpense := decode[db.Expense](t, h.request(t, "GET", path+"/expenses/"+createdExpense.ID, token, nil, 200))
	if gotExpense.Amount != 0 || gotExpense.OdoReading != 0 || gotExpense.DistanceUnit != db.MILES {
		t.Fatalf("zero-valued expense edit was discarded: %+v", gotExpense)
	}
}
