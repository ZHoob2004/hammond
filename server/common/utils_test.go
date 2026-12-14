package common

import (
	"math"
	"testing"
)

func TestConversions(t *testing.T) {
	cases := []struct {
		name string
		got, want float32
	}{
		{"US gallons to litres", GallonToLitre(10), 37.85411784},
		{"litres to US gallons", LitreToGallon(37.85411784), 10},
		{"miles to kilometres", MilesToKm(100), 160.9344},
		{"kilometres to miles", KmToMiles(160.9344), 100},
		{"US gallon round trip", LitreToGallon(GallonToLitre(13.5)), 13.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if math.Abs(float64(tc.got-tc.want)) > 0.0001 {
				t.Fatalf("got %v, want %v", tc.got, tc.want)
			}
		})
	}
}
