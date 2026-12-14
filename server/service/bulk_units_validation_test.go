package service

import (
	"math"
	"testing"

	"hammond/common"
	"hammond/db"
	"hammond/models"
)

func TestBulkNumericConversionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		reading int
		factor  float64
		want    int
	}{
		{0, common.KmPerMile, 0},
		{100000, common.KmPerMile, 160934},
		{160934, 1 / common.KmPerMile, 100000},
		{1150, common.KmPerMile, 1851},
		{1851, 1 / common.KmPerMile, 1150},
	} {
		got, err := bulkOdometer(tc.reading, tc.factor)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: got %d, %v", tc, got, err)
		}
	}
	for _, reading := range []int{-1, int(^uint(0) >> 1)} {
		if _, err := bulkOdometer(reading, common.KmPerMile); err == nil {
			t.Fatalf("accepted invalid odometer %d", reading)
		}
	}
	if _, err := bulkOdometer(int(9007199254740991), common.KmPerMile); err == nil {
		t.Fatal("accepted overflow after conversion")
	}
	for _, value := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), math.MaxFloat32} {
		if _, err := bulkFloat(value, 2); err == nil {
			t.Fatalf("accepted invalid quantity %v", value)
		}
	}
	if _, err := bulkFloat(math.SmallestNonzeroFloat32, 0.01); err == nil {
		t.Fatal("accepted underflow")
	}
	if zero, err := bulkFloat(0, 2); err != nil || zero != 0 {
		t.Fatal("zero changed")
	}
	from, to := int(db.KILOGRAM), int(db.US_GALLON)
	req := models.BulkUnitRequest{Kind: "fuel", Mode: "relabel", FromUnit: &from, ToUnit: &to}
	if factor, err := bulkFactor(req); err != nil || factor != 1 {
		t.Fatal("explicit metadata repair should allow known units")
	}
	req.Mode = "convert"
	if _, err := bulkFactor(req); err == nil {
		t.Fatal("mass-to-volume conversion accepted")
	}
	req.Mode, from = "relabel", 999
	if _, err := bulkFactor(req); err == nil {
		t.Fatal("unknown source accepted")
	}
	from, to = int(db.LITRE), 999
	if _, err := bulkFactor(req); err == nil {
		t.Fatal("unknown target accepted")
	}
}

func TestVehicleFuelSummaryUsesCompatibleUnits(t *testing.T) {
	vehicle := db.Vehicle{FuelUnit: db.US_GALLON, Fillups: []db.Fillup{
		{Currency: "USD", FuelUnit: db.US_GALLON, FuelQuantity: 10, TotalAmount: 35},
		{Currency: "USD", FuelUnit: db.LITRE, FuelQuantity: float32(10 * common.LitresPerUSGallon), TotalAmount: 35},
		{Currency: "CAD", FuelUnit: db.KILOGRAM, FuelQuantity: 20, TotalAmount: 50},
		{Currency: "EUR", FuelUnit: db.US_GALLON, FuelQuantity: 0, TotalAmount: 3},
	}, Expenses: []db.Expense{{Currency: "AUD", Amount: 5}}}
	stats := GetUnitNormalizedVehicleStats(&vehicle)
	if len(stats) != 4 {
		t.Fatal(stats)
	}
	for _, row := range stats {
		if row.FuelAveragesAvailable == nil {
			t.Fatal("missing availability")
		}
		switch row.Currency {
		case "USD":
			if !*row.FuelAveragesAvailable || math.Abs(float64(row.AvgFuelQty)-10) > 1e-5 ||
				math.Abs(float64(row.AvgFuelPrice)-3.5) > 1e-5 || row.ExpenditureTotal != 70 {
				t.Fatalf("wrong normalized summary: %+v", row)
			}
		case "CAD", "EUR", "AUD":
			if *row.FuelAveragesAvailable || row.AvgFuelQty != 0 || row.AvgFuelPrice != 0 || row.ExpenditureTotal <= 0 {
				t.Fatalf("incompatible, zero-volume or expense-only summary: %+v", row)
			}
		}
	}
	if vehicle.Fillups[1].FuelUnit != db.LITRE || vehicle.Fillups[1].FuelQuantity != float32(10 * common.LitresPerUSGallon) {
		t.Fatal("normalization mutated original records")
	}
}
