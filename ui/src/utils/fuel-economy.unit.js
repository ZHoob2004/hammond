import { formatFuelEconomy, fuelEconomyDraft } from './fuel-economy'

const totals = { distanceKm: 600 * 1.609344, fuelLitres: 20 * 3.785411784, intervals: 2 }

it('displays weighted economy in all three supported formats', () => {
  expect(formatFuelEconomy(totals, 'mpg')).toBe('30.0 MPG (US)')
  expect(formatFuelEconomy(totals, 'km_litre')).toBe('12.8 km/L')
  expect(formatFuelEconomy(totals, 'litre_100km')).toBe('7.8 L/100 km')
  expect(formatFuelEconomy(totals, 'invalid')).toBe('7.8 L/100 km')
  for (const value of [null, {}, { ...totals, intervals: 0 }, { ...totals, fuelLitres: 0 }, { ...totals, distanceKm: Infinity }]) {
    expect(formatFuelEconomy(value, 'mpg')).toBe('—')
  }
})

it('sends complete valid drafts only and preserves edit identity and units', () => {
  const row = { odoReading: 1000, distanceUnit: 1, fuelUnit: 0, fuelQuantity: 50, isTankFull: true, date: new Date('2024-01-01T12:00:00Z') }
  expect(fuelEconomyDraft('vehicle', row, 'editing')).toEqual({
    vehicleId: 'vehicle',
    body: { fillupId: 'editing', odoReading: 1000, distanceUnit: 1, fuelUnit: 0, fuelQuantity: 50, isTankFull: true, hasMissedFillup: false, date: '2024-01-01T12:00:00.000Z' },
  })
  for (const invalid of [
    { isTankFull: false }, { hasMissedFillup: true }, { odoReading: '' }, { odoReading: 123.4 },
    { odoReading: 0 }, { distanceUnit: null }, { fuelUnit: 4 }, { fuelQuantity: null },
    { fuelQuantity: 0 }, { date: 'invalid' }, { date: null },
  ]) expect(fuelEconomyDraft('vehicle', { ...row, ...invalid })).toBeNull()
  expect(fuelEconomyDraft('', row)).toBeNull()
})
