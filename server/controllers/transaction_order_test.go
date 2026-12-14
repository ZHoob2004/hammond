package controllers_test

import (
	"reflect"
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
	"gorm.io/gorm/clause"
)

func TestTransactionHistoryOrdering(t *testing.T) {
	h := newAPIHarness(t, true)
	token := h.login(t, testfixture.AdminEmail, testfixture.Password).Token
	v := decode[db.Vehicle](t, h.request(t, "POST", "/vehicles", token, map[string]any{
		"nickname": "Ordering", "registration": "ORDER-1", "make": "Example", "model": "Sedan", "fuelUnit": 2, "fuelType": 0,
	}, 201))
	start := time.Date(2024, 3, 4, 8, 0, 0, 0, time.UTC)
	// The same instant is represented with a different offset. Insert out of
	// order, and include equal timestamps with reverse numeric mixed units.
	dates := []time.Time{start.Add(4*time.Hour), start, start.Add(4*time.Hour).In(time.FixedZone("west", -7*3600)), start.Add(6*time.Hour)}
	readings := []int{1000, 900, 1700, 1200}
	units := []db.DistanceUnit{db.MILES, db.MILES, db.KILOMETERS, db.MILES}
	var fillups []db.Fillup
	var expenses []db.Expense
	full := true
	for i, date := range dates {
		fillup := db.Fillup{VehicleID:v.ID, UserID:h.fixture.Admin.ID, Date:date, OdoReading:readings[i], DistanceUnit:units[i], FuelUnit:db.US_GALLON, FuelQuantity:10, PerUnitPrice:3, TotalAmount:30, IsTankFull:&full, Currency:"USD"}
		expense := db.Expense{VehicleID:v.ID, UserID:h.fixture.Admin.ID, Date:date, OdoReading:readings[i], DistanceUnit:units[i], Amount:10, ExpenseType:"Ordering", Currency:"USD"}
		if err := db.DB.Omit(clause.Associations).Create(&fillup).Error; err != nil { t.Fatal(err) }
		if err := db.DB.Omit(clause.Associations).Create(&expense).Error; err != nil { t.Fatal(err) }
		fillups = append(fillups, fillup)
		expenses = append(expenses, expense)
	}
	wantFillups := []string{fillups[3].ID,fillups[2].ID,fillups[0].ID,fillups[1].ID}
	wantExpenses := []string{expenses[3].ID,expenses[2].ID,expenses[0].ID,expenses[1].ID}
	check := func(gotFillups []db.Fillup, gotExpenses []db.Expense) {
		t.Helper()
		fs, es := []string{}, []string{}
		for _, f := range gotFillups { fs = append(fs, f.ID) }
		for _, e := range gotExpenses { es = append(es, e.ID) }
		if !reflect.DeepEqual(fs,wantFillups) || !reflect.DeepEqual(es,wantExpenses) { t.Fatalf("ordering: fillups %v want %v; expenses %v want %v",fs,wantFillups,es,wantExpenses) }
	}
	p := "/vehicles/"+v.ID
	check(decode[[]db.Fillup](t,h.request(t,"GET",p+"/fillups",token,nil,200)), decode[[]db.Expense](t,h.request(t,"GET",p+"/expenses",token,nil,200)))
	detail := decode[db.Vehicle](t,h.request(t,"GET",p,token,nil,200))
	check(detail.Fillups,detail.Expenses)
	for _, path := range []string{"/me/vehicles","/vehicles"} {
		vehicles := decode[[]db.Vehicle](t,h.request(t,"GET",path,token,nil,200))
		found := false
		for _, vehicle := range vehicles { if vehicle.ID == v.ID { found = true; check(vehicle.Fillups,vehicle.Expenses) } }
		if !found { t.Fatalf("vehicle missing from %s",path) }
	}
	latest, err := db.GetLatestFillupsByVehicleId(v.ID)
	if err != nil || latest.ID != wantFillups[0] { t.Fatalf("latest fillup: %v %v",latest,err) }
	latestExpense, err := db.GetLatestExpenseByVehicleId(v.ID)
	if err != nil || latestExpense.ID != wantExpenses[0] { t.Fatalf("latest expense: %v %v",latestExpense,err) }
	filtered, err := db.GetFillupsByVehicleIdSince(v.ID,start.Add(4*time.Hour))
	if err != nil || len(*filtered) != 3 || (*filtered)[1].ID != fillups[2].ID { t.Fatalf("time-zone filter: %v %v",filtered,err) }

	// Editing the date/time preserves the exact supplied instant across the API.
	edit := map[string]any{"vehicleId":v.ID,"userId":h.fixture.Admin.ID,"date":"2024-03-04T15:42:31-07:00","odoReading":1200,"fuelUnit":2,"fuelQuantity":10,"perUnitPrice":3,"totalAmount":30,"isTankFull":true}
	h.request(t,"PUT",p+"/fillups/"+fillups[3].ID,token,edit,200)
	got := decode[db.Fillup](t,h.request(t,"GET",p+"/fillups/"+fillups[3].ID,token,nil,200))
	want, _ := time.Parse(time.RFC3339,"2024-03-04T15:42:31-07:00")
	if !got.Date.Equal(want) { t.Fatalf("timestamp lost: %s want %s",got.Date,want) }
}
