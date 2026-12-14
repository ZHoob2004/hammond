export const FUEL_ECONOMY_OPTIONS = [
  { value: 'mpg', label: 'MPG (US)' },
  { value: 'km_litre', label: 'km/L' },
  { value: 'litre_100km', label: 'L/100 km' },
]

export function fuelEconomyFormat(value) {
  return FUEL_ECONOMY_OPTIONS.some(option => option.value === value) ? value : 'litre_100km'
}
