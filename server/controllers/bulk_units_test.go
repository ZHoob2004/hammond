package controllers_test

import (
	"math"
	"reflect"
	"testing"
	"time"

	"hammond/common"
	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"

	"gorm.io/gorm/clause"
)

func unitRequest(kind, mode string, from, to int) models.BulkUnitRequest {
	return models.BulkUnitRequest{Kind: kind, Mode: mode, FromUnit: &from, ToUnit: &to}
}

func previewKeys(p models.BulkUnitPreview) []string {
	keys := make([]string, 0, len(p.Rows))
	for _, row := range p.Rows {
		keys = append(keys, row.Key)
	}
	return keys
}

func TestBulkFuelUnitCorrection(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password).Token
	p := "/vehicles/" + h.fixture.MilesVehicle.ID
	preview := func(req models.BulkUnitRequest) models.BulkUnitPreview {
		t.Helper()
		return decode[models.BulkUnitPreview](t, h.request(t, "POST", p+"/bulk-units/preview", admin, req, 200))
	}
	read := func(id string) db.Fillup {
		t.Helper()
		var row db.Fillup
		if err := db.DB.First(&row, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	report := func() []models.MileageModel {
		t.Helper()
		return decode[[]models.MileageModel](t, h.request(t, "GET", p+"/mileage?since=2024-01-01T00%3A00%3A00Z&mileageOption=mpg", admin, nil, 200))
	}
	beforeReport := report()
	beforeStats := decode[[]models.VehicleStatsModel](t, h.request(t, "GET", p+"/stats", admin, nil, 200))
	req := unitRequest("fuel", "convert", int(db.US_GALLON), int(db.GALLON))
	req.FromDate, req.ToDate = "2024-01-15", "2024-01-15"
	h.request(t, "POST", p+"/bulk-units/preview", "", req, 401)
	h.request(t, "POST", p+"/bulk-units/preview", driver, req, 403)
	h.request(t, "POST", "/vehicles/"+h.fixture.KmVehicle.ID+"/bulk-units/preview", admin, req, 403)
	pv := preview(req)
	if pv.FillupCount != 3 || pv.ExpenseCount != 0 || len(pv.Rows) != 3 || pv.PreviewToken == "" {
		t.Fatalf("unexpected preview: %+v", pv)
	}
	var selected models.BulkUnitRow
	originals := make(map[string]db.Fillup)
	for _, item := range pv.Rows {
		row := read(item.ID)
		originals[item.ID] = row
		if item.BeforeQuantity != row.FuelQuantity || item.BeforePrice != row.PerUnitPrice || row.FuelUnit != db.US_GALLON {
			t.Fatal("preview mutated records or returned incorrect source values")
		}
		if item.BeforeReading == 10300 {
			selected = item
		}
	}
	if selected.ID == "" {
		t.Fatal("missing closing fillup")
	}
	factor := common.LitresPerUSGallon / common.LitresPerImperialGallon
	if math.Abs(float64(selected.AfterQuantity)-10*factor) > 1e-5 ||
		math.Abs(float64(selected.AfterPrice)-3.5/factor) > 1e-5 {
		t.Fatalf("incorrect preview conversion: %+v", selected)
	}
	apply := models.BulkUnitApplyRequest{BulkUnitRequest: req, PreviewToken: pv.PreviewToken, SelectedKeys: []string{selected.Key}}
	h.request(t, "POST", p+"/bulk-units/apply", driver, apply, 403)
	invalid := apply
	invalid.SelectedKeys = []string{selected.Key, selected.Key}
	h.request(t, "POST", p+"/bulk-units/apply", admin, invalid, 422)
	invalid.SelectedKeys = []string{selected.Key, "fillup:not-previewed"}
	h.request(t, "POST", p+"/bulk-units/apply", admin, invalid, 422)
	invalid.SelectedKeys = nil
	h.request(t, "POST", p+"/bulk-units/apply", admin, invalid, 422)
	invalid = apply
	invalid.PreviewToken = "invalid"
	h.request(t, "POST", p+"/bulk-units/apply", admin, invalid, 409)
	if !reflect.DeepEqual(read(selected.ID), originals[selected.ID]) {
		t.Fatal("rejected apply changed the source record")
	}
	result := decode[models.BulkUnitCounts](t, h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 200))
	if result.FillupCount != 1 || result.ExpenseCount != 0 {
		t.Fatal(result)
	}
	for id, old := range originals {
		want := old
		if id == selected.ID {
			want.FuelUnit, want.FuelQuantity, want.PerUnitPrice = db.GALLON, selected.AfterQuantity, selected.AfterPrice
		}
		if got := read(id); !reflect.DeepEqual(got, want) {
			t.Fatalf("unrelated data changed: got %+v want %+v", got, want)
		}
	}
	h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 409)
	afterStats := decode[[]models.VehicleStatsModel](t, h.request(t, "GET", p+"/stats", admin, nil, 200))
	if len(beforeStats) != 1 || len(afterStats) != 1 ||
		afterStats[0].FuelAveragesAvailable == nil || !*afterStats[0].FuelAveragesAvailable ||
		math.Abs(float64(afterStats[0].AvgFuelQty-beforeStats[0].AvgFuelQty)) > 1e-5 ||
		math.Abs(float64(afterStats[0].AvgFuelPrice-beforeStats[0].AvgFuelPrice)) > 1e-5 ||
		afterStats[0].ExpenditureTotal != beforeStats[0].ExpenditureTotal {
		t.Fatalf("physical volume conversion distorted summary: %+v vs %+v", afterStats, beforeStats)
	}
	afterReport := report()
	if len(afterReport) != len(beforeReport) {
		t.Fatal("report length changed")
	}
	for i := range afterReport {
		if math.Abs(float64(afterReport[i].Mileage-beforeReport[i].Mileage)) > 1e-4 {
			t.Fatalf("physical conversion changed normalized economy: %+v vs %+v", afterReport[i], beforeReport[i])
		}
	}
	// Reverse physical conversion, then relabel a single record without
	// touching its numeric quantity, price or total.
	reverse := unitRequest("fuel", "convert", int(db.GALLON), int(db.US_GALLON))
	pv = preview(reverse)
	if len(pv.Rows) != 1 {
		t.Fatal(pv)
	}
	h.request(t, "POST", p+"/bulk-units/apply", admin, models.BulkUnitApplyRequest{
		BulkUnitRequest: reverse, PreviewToken: pv.PreviewToken, SelectedKeys: previewKeys(pv),
	}, 200)
	got := read(selected.ID)
	if got.FuelUnit != db.US_GALLON || math.Abs(float64(got.FuelQuantity-originals[selected.ID].FuelQuantity)) > 1e-5 ||
		math.Abs(float64(got.PerUnitPrice-originals[selected.ID].PerUnitPrice)) > 1e-5 {
		t.Fatal("reverse conversion incorrect")
	}
	relabel := unitRequest("fuel", "relabel", int(db.US_GALLON), int(db.LITRE))
	pv = preview(relabel)
	h.request(t, "POST", p+"/bulk-units/apply", admin, models.BulkUnitApplyRequest{
		BulkUnitRequest: relabel, PreviewToken: pv.PreviewToken, SelectedKeys: []string{selected.Key},
	}, 200)
	got.FuelUnit = db.LITRE
	if !reflect.DeepEqual(read(selected.ID), got) {
		t.Fatal("fuel relabel changed numeric or unrelated data")
	}
	vehicle := decode[db.Vehicle](t, h.request(t, "GET", p, admin, nil, 200))
	if vehicle.FuelUnit != db.US_GALLON {
		t.Fatal("bulk editing must not change the vehicle default")
	}
}

func TestBulkOdometerConversion(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	p := "/vehicles/" + h.fixture.MilesVehicle.ID
	start := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	now := time.Now()
	zero := db.Expense{VehicleID: h.fixture.MilesVehicle.ID, UserID: h.fixture.Admin.ID, Date: start, DistanceUnit: db.MILES, OdoReading: 0, Amount: 12}
	km := db.Expense{VehicleID: h.fixture.MilesVehicle.ID, UserID: h.fixture.Admin.ID, Date: start, DistanceUnit: db.KILOMETERS, OdoReading: 16000, Amount: 20}
	deleted := db.Expense{VehicleID: h.fixture.MilesVehicle.ID, UserID: h.fixture.Admin.ID, Date: start, DistanceUnit: db.MILES, OdoReading: 1000}
	deleted.DeletedAt = &now
	foreign := db.Expense{VehicleID: h.fixture.KmVehicle.ID, UserID: h.fixture.Driver.ID, Date: start, DistanceUnit: db.MILES, OdoReading: 1000}
	for _, e := range []*db.Expense{&zero, &km, &deleted, &foreign} {
		if err := db.DB.Omit(clause.Associations).Create(e).Error; err != nil {
			t.Fatal(err)
		}
	}
	preview := func(req models.BulkUnitRequest) models.BulkUnitPreview {
		t.Helper()
		return decode[models.BulkUnitPreview](t, h.request(t, "POST", p+"/bulk-units/preview", admin, req, 200))
	}
	getExpense := func(id string) db.Expense {
		t.Helper()
		var row db.Expense
		if err := db.DB.First(&row, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	getFillup := func(id string) db.Fillup {
		t.Helper()
		var row db.Fillup
		if err := db.DB.First(&row, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	unchanged := []db.Expense{getExpense(km.ID), getExpense(deleted.ID), getExpense(foreign.ID)}
	req := unitRequest("odometer", "convert", int(db.MILES), int(db.KILOMETERS))
	pv := preview(req)
	if pv.FillupCount != 4 || pv.ExpenseCount != 2 || len(pv.Rows) != 6 {
		t.Fatalf("incorrect selection: %+v", pv)
	}
	fillups, expenses := map[string]db.Fillup{}, map[string]db.Expense{}
	for _, row := range pv.Rows {
		if row.AfterReading != int(math.Round(float64(row.BeforeReading)*common.KmPerMile)) {
			t.Fatal(row)
		}
		if row.Kind == "fillup" {
			fillups[row.ID] = getFillup(row.ID)
		} else {
			expenses[row.ID] = getExpense(row.ID)
		}
	}
	reportURL := p + "/mileage?since=2024-01-01T00%3A00%3A00Z&mileageOption=mpg"
	before := decode[[]models.MileageModel](t, h.request(t, "GET", reportURL, admin, nil, 200))
	apply := models.BulkUnitApplyRequest{BulkUnitRequest: req, PreviewToken: pv.PreviewToken, SelectedKeys: previewKeys(pv)}
	result := decode[models.BulkUnitCounts](t, h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 200))
	if result.FillupCount != 4 || result.ExpenseCount != 2 {
		t.Fatal(result)
	}
	for _, row := range pv.Rows {
		if row.Kind == "fillup" {
			want := fillups[row.ID]
			want.OdoReading, want.DistanceUnit = row.AfterReading, db.KILOMETERS
			if !reflect.DeepEqual(getFillup(row.ID), want) {
				t.Fatal("odometer conversion modified unrelated fillup data")
			}
		} else {
			want := expenses[row.ID]
			want.OdoReading, want.DistanceUnit = row.AfterReading, db.KILOMETERS
			if !reflect.DeepEqual(getExpense(row.ID), want) {
				t.Fatal("odometer conversion modified unrelated expense data")
			}
		}
	}
	for _, old := range unchanged {
		if !reflect.DeepEqual(getExpense(old.ID), old) {
			t.Fatal("unselected, deleted or other-vehicle record changed")
		}
	}
	h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 409)
	if empty := preview(req); len(empty.Rows) != 0 {
		t.Fatal("conversion can be repeated on already converted records")
	}
	after := decode[[]models.MileageModel](t, h.request(t, "GET", reportURL, admin, nil, 200))
	if len(after) != len(before) {
		t.Fatal("report length changed")
	}
	for i := range after {
		if math.Abs(float64(after[i].Mileage-before[i].Mileage)) > 0.05 {
			t.Fatalf("normalized mileage changed beyond integer rounding: %+v vs %+v", after[i], before[i])
		}
	}
	// Reverse conversion for the selected expense only; preserve zero
	// readings, other rows and the vehicle default.
	reverse := unitRequest("odometer", "convert", int(db.KILOMETERS), int(db.MILES))
	pv = preview(reverse)
	h.request(t, "POST", p+"/bulk-units/apply", admin, models.BulkUnitApplyRequest{
		BulkUnitRequest: reverse, PreviewToken: pv.PreviewToken, SelectedKeys: []string{"expense:"+zero.ID},
	}, 200)
	gotZero := getExpense(zero.ID)
	if gotZero.OdoReading != 0 || gotZero.DistanceUnit != db.MILES {
		t.Fatal("zero distance not preserved")
	}
	relabel := unitRequest("odometer", "relabel", int(db.KILOMETERS), int(db.MILES))
	pv = preview(relabel)
	beforeRelabel := getExpense(km.ID)
	h.request(t, "POST", p+"/bulk-units/apply", admin, models.BulkUnitApplyRequest{
		BulkUnitRequest: relabel, PreviewToken: pv.PreviewToken, SelectedKeys: []string{"expense:"+km.ID},
	}, 200)
	beforeRelabel.DistanceUnit = db.MILES
	if !reflect.DeepEqual(getExpense(km.ID), beforeRelabel) {
		t.Fatal("metadata-only correction changed numeric values")
	}
	if v := decode[db.Vehicle](t, h.request(t, "GET", p, admin, nil, 200)); v.DistanceUnit != nil {
		t.Fatal("bulk correction silently changed default")
	}
}

func TestBulkUnitValidationStalenessAndRollback(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	p := "/vehicles/" + h.fixture.MilesVehicle.ID
	preview := func(req models.BulkUnitRequest) models.BulkUnitPreview {
		t.Helper()
		return decode[models.BulkUnitPreview](t, h.request(t, "POST", p+"/bulk-units/preview", admin, req, 200))
	}
	for _, req := range []models.BulkUnitRequest{
		{}, unitRequest("odometer", "convert", 0, 0), unitRequest("odometer", "convert", 0, 2),
		unitRequest("fuel", "convert", int(db.LITRE), int(db.KILOGRAM)),
		unitRequest("fuel", "convert", int(db.KILOWATT_HOUR), int(db.MINUTE)),
		unitRequest("unknown", "convert", 0, 1), unitRequest("fuel", "unknown", 0, 1),
	} {
		h.request(t, "POST", p+"/bulk-units/preview", admin, req, 422)
	}
	req := unitRequest("odometer", "convert", 0, 1)
	badDate := req
	badDate.FromDate = "bad"
	h.request(t, "POST", p+"/bulk-units/preview", admin, badDate, 422)
	badDate = req
	badDate.FromDate, badDate.ToDate = "2024-02-02", "2024-02-01"
	h.request(t, "POST", p+"/bulk-units/preview", admin, badDate, 422)
	h.send(t, "POST", p+"/bulk-units/preview", admin, "application/json", []byte("{"), 422)
	h.send(t, "POST", p+"/bulk-units/apply", admin, "application/json", []byte("{"), 422)
	pv := preview(req)
	old := pv.Rows[0]
	apply := models.BulkUnitApplyRequest{BulkUnitRequest: req, PreviewToken: pv.PreviewToken, SelectedKeys: previewKeys(pv)}
	if err := db.DB.Model(&db.Fillup{}).Where("id = ?", old.ID).UpdateColumn("odo_reading", old.BeforeReading+1).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 409)
	pv = preview(req)
	apply.PreviewToken, apply.SelectedKeys = pv.PreviewToken, previewKeys(pv)
	// Force an error after the first fillup has been updated in the same
	// transaction. The entire batch must be rolled back.
	if err := db.DB.Exec("CREATE TRIGGER reject_bulk_test BEFORE UPDATE OF distance_unit ON expenses BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 500)
	if again := preview(req); again.PreviewToken != pv.PreviewToken {
		t.Fatal("failed transaction partially committed")
	}
	if err := db.DB.Exec("DROP TRIGGER reject_bulk_test").Error; err != nil {
		t.Fatal(err)
	}
	// Ownership is rechecked on confirmation, not only during preview.
	h.request(t, "POST", p+"/users/"+h.fixture.Driver.ID+"/transfer", admin, nil, 200)
	h.request(t, "POST", p+"/bulk-units/apply", admin, apply, 403)
}
