package models

import "time"

// Dates are inclusive UTC calendar dates (YYYY-MM-DD). Empty bounds
// select the entire history. Unit pointers distinguish a missing unit
// from the valid zero-valued miles/litres enums.
type BulkUnitRequest struct {
	Kind     string `json:"kind"`
	Mode     string `json:"mode"`
	FromUnit *int   `json:"fromUnit"`
	ToUnit   *int   `json:"toUnit"`
	FromDate string `json:"fromDate"`
	ToDate   string `json:"toDate"`
}

type BulkUnitApplyRequest struct {
	BulkUnitRequest
	PreviewToken string   `json:"previewToken"`
	SelectedKeys []string `json:"selectedKeys"`
}

type BulkUnitRow struct {
	Key            string    `json:"key"`
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Date           time.Time `json:"date"`
	UpdatedAt      time.Time `json:"updatedAt"`
	BeforeReading  int       `json:"beforeReading"`
	AfterReading   int       `json:"afterReading"`
	BeforeQuantity float32   `json:"beforeQuantity"`
	AfterQuantity  float32   `json:"afterQuantity"`
	BeforePrice    float32   `json:"beforePrice"`
	AfterPrice     float32   `json:"afterPrice"`
	TotalAmount    float32   `json:"totalAmount"`
	Currency       string    `json:"currency"`
}

type BulkUnitCounts struct {
	FillupCount  int `json:"fillupCount"`
	ExpenseCount int `json:"expenseCount"`
}

type BulkUnitPreview struct {
	BulkUnitCounts
	Rows         []BulkUnitRow `json:"rows"`
	PreviewToken string        `json:"previewToken"`
}
