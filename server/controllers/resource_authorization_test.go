package controllers_test

import (
	"testing"

	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"
)

func TestVehicleAndFileAuthorization(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	miles := "/vehicles/" + h.fixture.MilesVehicle.ID
	km := "/vehicles/" + h.fixture.KmVehicle.ID
	adminID, driverID := h.fixture.Admin.ID, h.fixture.Driver.ID

	// An admin who is not a member has no implicit access to private
	// vehicle records, reports, attachments or imports.
	for _, suffix := range []string{"", "/fillups", "/expenses", "/users", "/attachments", "/stats", "/fuelSubTypes", "/mileage", "/fuel-economy"} {
		h.request(t, "GET", km+suffix, admin, nil, 403)
	}
	for _, suffix := range []string{"/fillups", "/expenses", "/attachments", "/fuel-economy/preview"} {
		h.request(t, "POST", km+suffix, admin, map[string]any{}, 403)
	}
	h.request(t, "PUT", km, admin, map[string]any{}, 403)
	h.request(t, "DELETE", km, admin, nil, 403)
	h.request(t, "POST", "/import/generic", admin, map[string]any{"vehicleId": h.fixture.KmVehicle.ID, "timezone": "UTC", "data": []any{}}, 403)
	for _, path := range []string{"/vehicles", "/me/vehicles"} {
		list := decode[[]db.Vehicle](t, h.request(t, "GET", path, admin, nil, 200))
		if len(list) != 1 || list[0].ID != h.fixture.MilesVehicle.ID {
			t.Fatal("unassociated vehicle in list")
		}
	}
	h.request(t, "GET", miles, driver, nil, 200)
	h.request(t, "GET", miles+"/stats", driver, nil, 200)
	h.request(t, "PUT", miles, driver, map[string]any{}, 403)
	h.request(t, "DELETE", miles, driver, nil, 403)
	h.request(t, "POST", miles+"/users/"+driverID, driver, nil, 403)
	h.request(t, "DELETE", miles+"/users/"+adminID, driver, nil, 403)
	h.request(t, "POST", miles+"/users/"+driverID+"/transfer", driver, nil, 403)
	h.request(t, "POST", miles+"/users/not-an-account", admin, nil, 422)
	h.request(t, "POST", km+"/users/"+adminID+"/transfer", driver, nil, 422)
	if got := decode[db.Vehicle](t, h.request(t, "GET", km, driver, nil, 200)); !got.IsOwner {
		t.Fatal("failed transfer changed owner")
	}
	fillups := decode[[]db.Fillup](t, h.request(t, "GET", km+"/fillups", driver, nil, 200))
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		h.request(t, method, miles+"/fillups/"+fillups[0].ID, driver, map[string]any{}, 422)
	}
	expenses := decode[[]db.Expense](t, h.request(t, "GET", miles+"/expenses", driver, nil, 200))
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		h.request(t, method, km+"/expenses/"+expenses[0].ID, driver, map[string]any{}, 422)
	}
	body := map[string]any{
		"vehicleId": h.fixture.KmVehicle.ID, "userId": driverID, "date": "2025-01-01T12:00:00Z",
		"odoReading": 12000, "fuelUnit": 2, "fuelQuantity": 10, "perUnitPrice": 4, "totalAmount": 40,
		"isTankFull": true, "distanceUnit": 0,
	}
	h.request(t, "POST", miles+"/fillups", driver, body, 422)
	body["vehicleId"], body["userId"] = h.fixture.KmVehicle.ID, adminID
	h.request(t, "POST", km+"/fillups", driver, body, 403)
	body["vehicleId"], body["userId"] = h.fixture.MilesVehicle.ID, adminID
	entry := decode[db.Fillup](t, h.request(t, "POST", miles+"/fillups", driver, body, 201))
	body["vehicleId"] = h.fixture.KmVehicle.ID
	h.request(t, "PUT", miles+"/fillups/"+entry.ID, driver, body, 422)
	body["vehicleId"], body["userId"] = h.fixture.MilesVehicle.ID, driverID
	h.request(t, "PUT", miles+"/fillups/"+entry.ID, driver, body, 200)
	h.request(t, "GET", miles+"/fillups/"+entry.ID, admin, nil, 200)
	expenseBody := map[string]any{
		"vehicleId": h.fixture.KmVehicle.ID, "userId": adminID, "date": "2025-01-01T12:00:00Z",
		"odoReading": 12000, "amount": 10, "expenseType": "Test",
	}
	h.request(t, "POST", km+"/expenses", driver, expenseBody, 403)
	h.request(t, "POST", miles+"/expenses", driver, expenseBody, 422)

	// Private quick receipts are not shared just because their uploader
	// and the caller share a vehicle. Vehicle attachments are shared.
	receipts := decode[[]db.QuickEntry](t, h.request(t, "GET", "/me/quickEntries", admin, nil, 200))
	if len(receipts) != 2 {
		t.Fatal(receipts)
	}
	if got := decode[[]db.QuickEntry](t, h.request(t, "GET", "/quickEntries", driver, nil, 200)); len(got) != 0 {
		t.Fatal("another user's receipts leaked")
	}
	p := "/quickEntries/" + receipts[0].ID
	h.request(t, "GET", p, driver, nil, 422)
	h.request(t, "POST", p+"/process", driver, nil, 422)
	h.request(t, "DELETE", p, driver, nil, 422)
	file := "/attachments/" + receipts[0].AttachmentID + "/file"
	h.request(t, "GET", file, driver, nil, 403)
	h.request(t, "GET", file+"?access_token="+admin, "", nil, 401)
	h.request(t, "GET", file, admin, nil, 200)
	attachments := decode[[]db.Attachment](t, h.request(t, "GET", miles+"/attachments", driver, nil, 200))
	if len(attachments) == 0 {
		t.Fatal("shared vehicle attachments not accessible")
	}
	h.request(t, "GET", "/attachments/"+attachments[0].ID+"/file", driver, nil, 200)
	h.request(t, "DELETE", miles+"/users/"+driverID, admin, nil, 200)
	h.request(t, "GET", miles, driver, nil, 403)
	h.request(t, "GET", "/attachments/"+attachments[0].ID+"/file", driver, nil, 403)
	// Historical attribution to a removed member is still editable by
	// the current owner without changing that attribution.
	body["userId"] = driverID
	h.request(t, "PUT", miles+"/fillups/"+entry.ID, admin, body, 200)
	h.request(t, "POST", miles+"/users/"+driverID, admin, nil, 200)
	h.request(t, "GET", miles, driver, nil, 200)
	shares := decode[[]models.UserVehicleSimpleModel](t, h.request(t, "GET", miles+"/users", admin, nil, 200))
	if len(shares) != 2 {
		t.Fatal("re-sharing created duplicate associations")
	}
}
