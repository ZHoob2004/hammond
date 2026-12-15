package controllers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"hammond/controllers"
	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"

	"github.com/gin-gonic/gin"
)

type apiHarness struct {
	router  *gin.Engine
	fixture *testfixture.Fixture
}

func newAPIHarness(t *testing.T, seeded bool) *apiHarness {
	t.Helper()
	t.Setenv("CONFIG", t.TempDir())
	assets := t.TempDir()
	t.Setenv("DATA", assets)
	t.Setenv("JWT_SECRET", "test-only-regression-key")
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	h := &apiHarness{}
	if seeded {
		h.fixture, err = testfixture.Seed(assets)
		if err != nil { t.Fatal(err) }
	}
	gin.SetMode(gin.TestMode)
	h.router = gin.New()
	api := h.router.Group("/api")
	controllers.RegisterAnonController(api)
	controllers.RegisterAnonMasterConroller(api)
	controllers.RegisterSetupController(api)
	api.Use(controllers.AuthMiddleware(true))
	controllers.RegisterUserController(api)
	controllers.RegisterMastersController(api)
	controllers.RegisterAuthController(api)
	controllers.RegisterVehicleController(api)
	controllers.RegisterFilesController(api)
	controllers.RegisteImportController(api)
	controllers.RegisterReportsController(api)
	return h
}

func (h *apiHarness) send(t *testing.T, method, path, token, contentType string, body []byte, want int) []byte {
	t.Helper()
	req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if token != "" { req.Header.Set("Authorization", token) }
	w := httptest.NewRecorder()
	h.router.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w.Body.Bytes()
}

func (h *apiHarness) request(t *testing.T, method, path, token string, body any, want int) []byte {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil { t.Fatal(err) }
	return h.send(t, method, path, token, "application/json", data, want)
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(data, &result); err != nil { t.Fatalf("decode %s: %v", data, err) }
	return result
}

func (h *apiHarness) login(t *testing.T, email, password string) models.LoginResponse {
	t.Helper()
	auth := decode[models.LoginResponse](t, h.request(t, "POST", "/login", "", map[string]string{"email": email, "password": password}, 200))
	if auth.Token == "" || auth.RefreshToken == "" { t.Fatal("missing login tokens") }
	return auth
}

func TestInitializeAccountAndSettings(t *testing.T) {
	h := newAPIHarness(t, false)
	status := decode[map[string]any](t, h.request(t, "GET", "/system/status", "", nil, 200))
	if status["initialized"] != false { t.Fatal(status) }
	email := "owner@example.test"
	password := "initial-test-password"
	h.request(t, "POST", "/auth/initialize", "", map[string]any{
		"name": "Test owner", "email": email, "password": password, "currency": "USD", "distanceUnit": 0,
	}, 201)
	status = decode[map[string]any](t, h.request(t, "GET", "/system/status", "", nil, 200))
	if status["initialized"] != true { t.Fatal(status) }
	h.request(t, "POST", "/auth/initialize", "", map[string]any{
		"name": "Unexpected owner", "email": "unexpected@example.test", "password": password, "currency": "USD", "distanceUnit": 0,
	}, 422)
	auth := h.login(t, email, password)
	if auth.Role != "ADMIN" { t.Fatal(auth.Role) }
	h.request(t, "GET", "/me", "not-a-valid-token", nil, 401)
	raw := h.request(t, "GET", "/me", auth.Token, nil, 200)
	if bytes.Contains(raw, []byte("\"password\"")) { t.Fatal("password hash exposed") }
	h.request(t, "POST", "/settings", auth.Token, map[string]any{"currency": "CAD", "distanceUnit": 1}, 200)
	setting := decode[db.Setting](t, h.request(t, "GET", "/settings", auth.Token, nil, 200))
	if setting.Currency != "CAD" || setting.DistanceUnit != db.KILOMETERS { t.Fatal(setting) }
	h.request(t, "POST", "/me/settings", auth.Token, map[string]any{
		"currency": "USD", "distanceUnit": 0, "dateFormat": "yyyy/MM/dd",
	}, 200)
	me := decode[db.User](t, h.request(t, "GET", "/me", auth.Token, nil, 200))
	if me.Currency != "USD" || me.DistanceUnit != db.MILES || me.DateFormat != "yyyy/MM/dd" { t.Fatal(me) }
	h.request(t, "POST", "/changePassword", auth.Token, map[string]string{"oldPassword": "incorrect", "newPassword": "changed-test-password"}, 403)
	h.request(t, "POST", "/changePassword", auth.Token, map[string]string{"oldPassword": password, "newPassword": "changed-test-password"}, 200)
	h.request(t, "POST", "/login", "", map[string]string{"email": email, "password": password}, 403)
	auth = h.login(t, email, "changed-test-password")
	h.request(t, "POST", "/register", auth.Token, map[string]any{
		"name": "Test driver", "email": "second@example.test", "password": testfixture.Password, "role": 1,
	}, 201)
	driver := h.login(t, "second@example.test", testfixture.Password)
	driverModel := decode[db.User](t, h.request(t, "GET", "/me", driver.Token, nil, 200))
	if driverModel.Currency != "CAD" || driverModel.DistanceUnit != db.KILOMETERS || driver.Role != "USER" { t.Fatal(driverModel) }
	h.request(t, "POST", "/register", driver.Token, map[string]any{"email": "third@example.test", "password": testfixture.Password, "role": 0}, 403)
	h.request(t, "POST", "/users/"+driverModel.ID+"/disable", auth.Token, nil, 200)
	h.request(t, "POST", "/login", "", map[string]string{"email": driverModel.Email, "password": testfixture.Password}, 403)
	h.request(t, "POST", "/users/"+driverModel.ID+"/enable", auth.Token, nil, 200)
	h.login(t, driverModel.Email, testfixture.Password)
	users := decode[[]db.User](t, h.request(t, "GET", "/users", auth.Token, nil, 200))
	if len(users) != 2 { t.Fatalf("expected two users, got %d", len(users)) }
}

func TestVehicleAndTransactionsCRUD(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	owner := h.fixture.Admin.ID
	vehicleData := map[string]any{
		"nickname": "CRUD car", "registration": "TEST-003", "make": "Example", "model": "Hatch",
		"yearOfManufacture": 2019, "fuelUnit": 2, "fuelType": 0,
	}
	h.request(t, "POST", "/vehicles", token, map[string]any{}, 422)
	vehicle := decode[db.Vehicle](t, h.request(t, "POST", "/vehicles", token, vehicleData, 201))
	p := "/vehicles/" + vehicle.ID
	vehicleData["nickname"] = "Edited car"
	h.request(t, "PUT", p, token, vehicleData, 200)
	if got := decode[db.Vehicle](t, h.request(t, "GET", p, token, nil, 200)); got.Nickname != "Edited car" { t.Fatal(got) }

	fillup := map[string]any{
		"vehicleId": vehicle.ID, "userId": owner, "date": "2024-02-01T13:00:00Z",
		"odoReading": 12000, "fuelUnit": 2, "fuelQuantity": 10,
		"perUnitPrice": 3.5, "totalAmount": 35, "isTankFull": true,
		"hasMissedFillup": false, "fuelSubType": "87",
	}
	h.request(t, "POST", p+"/fillups", token, map[string]any{}, 422)
	first := decode[db.Fillup](t, h.request(t, "POST", p+"/fillups", token, fillup, 201))
	fillup["date"], fillup["odoReading"] = "2024-02-02T13:00:00Z", 12300
	second := decode[db.Fillup](t, h.request(t, "POST", p+"/fillups", token, fillup, 201))
	report := decode[[]models.MileageModel](t, h.request(t, "GET", p+"/mileage?since=2024-01-01T00%3A00%3A00Z&mileageOption=mpg", token, nil, 200))
	if len(report) != 1 || report[0].Mileage != 30 { t.Fatal(report) }
	fillup["fuelQuantity"], fillup["totalAmount"] = 12, 42
	h.request(t, "PUT", p+"/fillups/"+second.ID, token, fillup, 200)
	got := decode[db.Fillup](t, h.request(t, "GET", p+"/fillups/"+second.ID, token, nil, 200))
	if got.FuelQuantity != 12 || got.TotalAmount != 42 || got.FuelUnit != db.US_GALLON || got.DistanceUnit != db.MILES { t.Fatal(got) }
	subtypes := decode[[]string](t, h.request(t, "GET", p+"/fuelSubTypes", token, nil, 200))
	if len(subtypes) != 1 || subtypes[0] != "87" { t.Fatal(subtypes) }

	expense := map[string]any{"vehicleId": vehicle.ID, "userId": owner, "date": "2024-02-03T13:00:00Z", "odoReading": 12320, "amount": 45, "expenseType": "Maintenance"}
	exp := decode[db.Expense](t, h.request(t, "POST", p+"/expenses", token, expense, 201))
	expense["amount"] = 50
	h.request(t, "PUT", p+"/expenses/"+exp.ID, token, expense, 200)
	if got := decode[db.Expense](t, h.request(t, "GET", p+"/expenses/"+exp.ID, token, nil, 200)); got.Amount != 50 { t.Fatal(got) }
	stats := decode[[]models.VehicleStatsModel](t, h.request(t, "GET", p+"/stats", token, nil, 200))
	if len(stats) != 1 || stats[0].CountFillups != 2 || stats[0].CountExpenses != 1 || stats[0].ExpenditureTotal != 127 { t.Fatal(stats) }
	query := url.Values{"start":{"2024-02-01T00:00:00Z"}, "end":{"2024-02-04T00:00:00Z"}}
	overall := decode[[]models.VehicleStatsModel](t, h.request(t, "GET", "/me/stats?"+query.Encode(), token, nil, 200))
	if len(overall) != 1 || overall[0].ExpenditureTotal != 127 { t.Fatal(overall) }
	h.request(t, "DELETE", p+"/fillups/"+first.ID, token, nil, 200)
	h.request(t, "GET", p+"/fillups/"+first.ID, token, nil, 422)
	h.request(t, "DELETE", p+"/expenses/"+exp.ID, token, nil, 200)
	h.request(t, "GET", p+"/expenses/"+exp.ID, token, nil, 422)
	h.request(t, "DELETE", p, token, nil, 200)
	h.request(t, "GET", p, token, nil, 403)
	var count int64
	if err := db.DB.Model(&db.Fillup{}).Where("vehicle_id = ?", vehicle.ID).Count(&count).Error; err != nil || count != 0 { t.Fatalf("delete did not remove fillups: %d, %v", count, err) }
}

func TestVehicleSharingAndOwnership(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	p := "/vehicles/"+h.fixture.MilesVehicle.ID
	owner := h.fixture.Admin.ID
	other := h.fixture.Driver.ID
	h.request(t, "DELETE", p, driver, nil, 403)
	h.request(t, "POST", p+"/users/"+owner+"/transfer", driver, nil, 403)
	h.request(t, "DELETE", p+"/users/"+owner, admin, nil, 422)
	h.request(t, "DELETE", p+"/users/"+other, admin, nil, 200)
	myVehicles := decode[[]db.Vehicle](t, h.request(t, "GET", "/me/vehicles", driver, nil, 200))
	if len(myVehicles) != 1 || myVehicles[0].ID != h.fixture.KmVehicle.ID { t.Fatal(myVehicles) }
	// Create a fresh vehicle for share/transfer so this test does not depend on
	// the existing soft-deleted join-table behavior.
	v := decode[db.Vehicle](t, h.request(t, "POST", "/vehicles", admin, map[string]any{"nickname":"Shared test", "registration":"TEST-004", "make":"Example", "model":"Car", "fuelUnit":2, "fuelType":0}, 201))
	p = "/vehicles/"+v.ID
	h.request(t, "POST", p+"/users/"+other, admin, nil, 200)
	h.request(t, "POST", p+"/users/"+other, admin, nil, 200)
	shares := decode[[]models.UserVehicleSimpleModel](t, h.request(t, "GET", p+"/users", admin, nil, 200))
	if len(shares) != 2 { t.Fatal(shares) }
	h.request(t, "POST", p+"/users/"+other+"/transfer", admin, nil, 200)
	newOwner, err := db.GetVehicleOwner(v.ID)
	if err != nil || newOwner != other { t.Fatalf("ownership: %s %v", newOwner, err) }
	h.request(t, "DELETE", p, admin, nil, 403)
	h.request(t, "DELETE", p, driver, nil, 200)
}

func (h *apiHarness) upload(t *testing.T, path, token, filename, content string, fields map[string]string, want int) []byte {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, value := range fields {
		if err := w.WriteField(name, value); err != nil { t.Fatal(err) }
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil { t.Fatal(err) }
	if _, err := part.Write([]byte(content)); err != nil { t.Fatal(err) }
	if err := w.Close(); err != nil { t.Fatal(err) }
	return h.send(t, "POST", path, token, w.FormDataContentType(), body.Bytes(), want)
}

func TestQuickEntryLifecycleAndAttachment(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	payload := "Synthetic receipt for regression test\n"
	entry := decode[db.QuickEntry](t, h.upload(t, "/quickEntries", token, "receipt.txt", payload, map[string]string{"comments":"Fixture receipt"}, 201))
	if entry.AttachmentID == "" || entry.ID == "" { t.Fatal(entry) }
	p := "/quickEntries/"+entry.ID
	if got := h.request(t, "GET", "/attachments/"+entry.AttachmentID+"/file", token, nil, 200); string(got) != payload { t.Fatalf("wrong file: %q", got) }
	h.request(t, "POST", p+"/process", token, nil, 200)
	if got := decode[db.QuickEntry](t, h.request(t, "GET", p, token, nil, 200)); got.ProcessDate == nil { t.Fatal("entry not processed") }
	h.request(t, "DELETE", p, token, nil, 204)
	h.request(t, "GET", p, token, nil, 422)
	vp := "/vehicles/"+h.fixture.MilesVehicle.ID
	h.upload(t, vp+"/attachments", token, "service.txt", "New service record", map[string]string{"title":"New service"}, 200)
	attachments := decode[[]db.Attachment](t, h.request(t, "GET", vp+"/attachments", token, nil, 200))
	if len(attachments) != 2 { t.Fatal(attachments) }
	for _, attachment := range attachments {
		if attachment.OriginalName == "service.txt" {
			if got := h.request(t, "GET", "/attachments/"+attachment.ID+"/file", token, nil, 200); string(got) != "New service record" { t.Fatal(string(got)) }
			return
		}
	}
	t.Fatal("uploaded attachment not found")
}

func TestImportAPI(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	v := h.fixture.MilesVehicle
	h.request(t, "POST", "/import/generic", token, map[string]any{}, 400)
	h.request(t, "POST", "/import/generic", token, map[string]any{
		"vehicleId":v.ID, "timezone":"UTC",
		"data":[]map[string]any{{"date":"2024-02-04T12:00:00.000Z","odoReading":11000,"fuelQuantity":10,"perUnitPrice":3.5,"totalAmount":35,"isTankFull":true,"comments":"Generic fixture"}},
	}, 200)
	header := strings.Join([]string{"Type","MPG","Date","Time","Vehicle","Odo","Tank","Price","Quantity","Total","Octane","Brand","Location","Tags","Payment","Pressure","Notes","Service"}, ",")+"\n"
	gas := fmt.Sprintf("Gas,30,2024-02-05,12:00,%s,11300,Full,3.5,10,35,87,Example,Station,,Card,,Fixture,\n", v.Nickname)
	h.upload(t, "/import/fuelly", token, "fuelly.csv", header+gas, nil, 200)
	h.upload(t, "/import/fuelly", token, "invalid.csv", header+strings.Replace(gas, v.Nickname, "Unknown vehicle", 1), nil, 422)
	fillups := decode[[]db.Fillup](t, h.request(t, "GET", "/vehicles/"+v.ID+"/fillups", token, nil, 200))
	if len(fillups) != 6 { t.Fatalf("expected 6 fillups, got %d", len(fillups)) }
	if fillups[0].Source != "Fuelly" || fillups[1].Source != "Generic Import" || fillups[0].FuelUnit != db.US_GALLON || fillups[1].FuelUnit != db.US_GALLON { t.Fatal(fillups[:2]) }
	// Fuelly CSVs do not carry an unambiguous unit field. Import must
	// continue to honor the configured vehicle fuel unit without guessing.
	for i, unit := range []db.FuelUnit{db.GALLON, db.LITRE} {
		if err := db.DB.Model(&db.Vehicle{}).Where("id = ?", v.ID).UpdateColumn("fuel_unit", unit).Error; err != nil {
			t.Fatal(err)
		}
		date := fmt.Sprintf("2024-02-0%d", 6+i)
		h.upload(t, "/import/fuelly", token, "fuelly.csv", header+strings.Replace(gas, "2024-02-05", date, 1), nil, 200)
		got := decode[[]db.Fillup](t, h.request(t, "GET", "/vehicles/"+v.ID+"/fillups", token, nil, 200))
		if got[0].FuelUnit != unit || got[0].FuelQuantity != 10 || got[0].Source != "Fuelly" {
			t.Fatalf("import changed configured unit or recorded quantity: %+v", got[0])
		}
	}
}
