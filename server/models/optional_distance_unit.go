package models

import (
	"encoding/json"
	"fmt"

	"hammond/db"
)

// OptionalDistanceUnit distinguishes omission (legacy update client) from
// explicit null (inherit the user's preference), and from miles (zero).
type OptionalDistanceUnit struct {
	Present bool `json:"-" form:"-"`
	Value *db.DistanceUnit `json:"-" form:"-"`
}

func (u *OptionalDistanceUnit) UnmarshalJSON(data []byte) error {
	var value *db.DistanceUnit
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value != nil && *value != db.MILES && *value != db.KILOMETERS {
		return fmt.Errorf("unsupported distance unit: %d", *value)
	}
	u.Present, u.Value = true, value
	return nil
}
