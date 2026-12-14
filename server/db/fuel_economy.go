package db

const DefaultFuelEconomyFormat = "litre_100km"

func ValidFuelEconomyFormat(value string) bool {
	switch value {
	case "mpg", "km_litre", "litre_100km":
		return true
	default:
		return false
	}
}
