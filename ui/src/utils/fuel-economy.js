export const FUEL_ECONOMY_OPTIONS = [
  { value: 'mpg', label: 'MPG (US)' },
  { value: 'km_litre', label: 'km/L' },
  { value: 'litre_100km', label: 'L/100 km' },
]

export function fuelEconomyFormat(value) {
  return FUEL_ECONOMY_OPTIONS.some(option => option.value === value) ? value : 'litre_100km'
}


// Display normalized totals in the selected account/chart format. Do not
// average the ratios of individual intervals or round before conversion.
export function formatFuelEconomy(totals, format) {
  if (!totals || !totals.intervals || !Number.isFinite(totals.distanceKm) ||
      !Number.isFinite(totals.fuelLitres) || totals.distanceKm <= 0 || totals.fuelLitres <= 0) return '—'
  const option = fuelEconomyFormat(format)
  const kmPerLitre = totals.distanceKm / totals.fuelLitres
  const value = option === 'mpg' ? kmPerLitre * 3.785411784 / 1.609344 :
    option === 'km_litre' ? kmPerLitre : 100 / kmPerLitre
  if (!Number.isFinite(value) || value <= 0) return '—'
  return value.toFixed(1) + ' ' + FUEL_ECONOMY_OPTIONS.find(item => item.value === option).label
}

// Only complete, potentially valid draft entries merit a read-only
// preview. Odometer suggestions from expenses are never mileage baselines.
export function fuelEconomyDraft(vehicleId, fillup, editingId = '') {
  if (!vehicleId || !fillup || fillup.isTankFull !== true || fillup.hasMissedFillup ||
      !Number.isSafeInteger(fillup.odoReading) || fillup.odoReading <= 0 ||
      ![0, 1].includes(fillup.distanceUnit) || ![0, 1, 2].includes(fillup.fuelUnit) ||
      !Number.isFinite(fillup.fuelQuantity) || fillup.fuelQuantity <= 0 ||
      !fillup.date || !Number.isFinite(new Date(fillup.date).getTime())) return null
  return {
    vehicleId,
    body: {
      fillupId: editingId,
      date: new Date(fillup.date).toISOString(),
      odoReading: fillup.odoReading,
      distanceUnit: fillup.distanceUnit,
      fuelQuantity: fillup.fuelQuantity,
      fuelUnit: fillup.fuelUnit,
      isTankFull: true,
      hasMissedFillup: false,
    },
  }
}
