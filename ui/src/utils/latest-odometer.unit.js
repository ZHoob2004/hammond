import { latestOdometer } from './latest-odometer'

const row = (date, odoReading, distanceUnit = 0, extra = {}) => ({ date, odoReading, distanceUnit, ...extra })
const older = '2024-01-15T08:00:00Z'
const newer = '2024-01-15T13:00:00Z'

it('uses the newest positive entry from either history rather than array order or historical maximum', () => {
  const vehicle = { fillups: [row(older, 10000), row(newer, 100)], expenses: [row('2024-01-16', 0)] }
  expect(latestOdometer(vehicle, 0)).toBe(100)
  expect(latestOdometer({ ...vehicle, expenses: [row('2024-01-16', 120)] }, 0)).toBe(120)
  expect(latestOdometer({ expenses: [row(newer, 20)] }, 0)).toBe(20)
})

it('normalizes mixed units and resolves equal timestamps by physical odometer', () => {
  const vehicle = { fillups: [row(newer, 1000)], expenses: [row(newer, 1600, 1)] }
  expect(latestOdometer(vehicle, 0)).toBe(1000)
  expect(latestOdometer(vehicle, 1)).toBe(1609)
  expect(latestOdometer({ fillups: [row(newer, 1609, 1)] }, 0)).toBe(1000)
})

it('ignores missing, deleted, invalid or nonpositive readings', () => {
  const vehicle = { fillups: [
    row(newer, 100, 0, { deletedAt: newer }), row(newer, 100, 7),
    row('invalid', 100), row(newer, -1), row(newer, Infinity), row(newer, 0),
  ] }
  expect(latestOdometer(vehicle, 0)).toBe('')
  expect(latestOdometer(null, 0)).toBe('')
  expect(latestOdometer(vehicle, 7)).toBe('')
})
