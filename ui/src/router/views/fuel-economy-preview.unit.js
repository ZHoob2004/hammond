import Fillup from './createFillup.vue'
import Vehicle from './vehicle.vue'
import axios from 'axios'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))
jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn() }))

const request = { vehicleId: 'one', body: { odoReading: 12345 } }
const totals = { distanceKm: 300 * 1.609344, fuelLitres: 10 * 3.785411784, intervals: 1 }

it('invalidates in-flight estimates immediately and ignores stale responses', async () => {
  const vm = { economyPreviewSerial: 0, economyPreviewTimer: null, economyPreviewPending: false, economyPreview: null }
  let complete
  axios.post.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
  const pending = Fillup.methods.fetchEconomyPreview.call(vm, request, 0)
  Fillup.methods.queueEconomyPreview.call(vm, null)
  complete({ data: totals })
  await pending
  expect(vm.economyPreview).toBeNull()
  expect(vm.economyPreviewPending).toBe(false)
  axios.post.mockResolvedValueOnce({ data: totals })
  await Fillup.methods.fetchEconomyPreview.call(vm, request, vm.economyPreviewSerial)
  expect(vm.economyPreview).toEqual(totals)
  expect(Fillup.computed.estimatedFuelEconomy.call({ ...vm, me: { fuelEconomyFormat: 'mpg' } })).toBe('30.0 MPG (US)')
})

it('debounces rapid changes and renders the latest valid response', async () => {
  jest.useFakeTimers()
  try {
    const vm = { economyPreviewSerial: 0, economyPreviewTimer: null, economyPreviewPending: false, economyPreview: totals }
    // Await the actual async method triggered by the debounce timer,
    // rather than assuming one microtask flush settles transpiled promises.
    vm.fetchEconomyPreview = jest.fn(Fillup.methods.fetchEconomyPreview.bind(vm))
    axios.post.mockClear()
    axios.post.mockResolvedValueOnce({ data: totals })
    Fillup.methods.queueEconomyPreview.call(vm, request)
    expect(vm.economyPreview).toBeNull()
    const latest = { ...request, body: { odoReading: 13000 } }
    Fillup.methods.queueEconomyPreview.call(vm, latest)
    expect(axios.post).not.toHaveBeenCalled()
    jest.runOnlyPendingTimers()
    expect(vm.fetchEconomyPreview).toHaveBeenCalledTimes(1)
    await vm.fetchEconomyPreview.mock.results[0].value
    expect(axios.post).toHaveBeenCalledTimes(1)
    expect(axios.post).toHaveBeenCalledWith('/api/vehicles/one/fuel-economy/preview', latest.body)
    expect(vm.economyPreview).toEqual(totals)
    expect(vm.economyPreviewPending).toBe(false)
  } finally {
    jest.useRealTimers()
  }
})

it('uses the saved default format rather than the temporary chart override', async () => {
  const vm = { economySerial: 0, vehicle: { id: 'one' }, economyTotals: null, me: { fuelEconomyFormat: 'mpg' }, mileageOption: 'mpg' }
  axios.get.mockResolvedValueOnce({ data: totals })
  await Vehicle.methods.fetchFuelEconomy.call(vm)
  expect(axios.get).toHaveBeenCalledWith('/api/vehicles/one/fuel-economy')
  expect(Vehicle.computed.averageFuelEconomy.call(vm)).toBe('30.0 MPG (US)')
  vm.mileageOption = 'litre_100km'
  expect(Vehicle.computed.averageFuelEconomy.call(vm)).toBe('30.0 MPG (US)')
  vm.me.fuelEconomyFormat = 'litre_100km'
  expect(Vehicle.computed.averageFuelEconomy.call(vm)).toBe('7.8 L/100 km')
})

it('places vehicle-wide average economy in the eighth statistics cell for each currency', () => {
  const vm = {
    stats: [
      { currency: 'USD', fuelAveragesAvailable: true, avgFuelQty: 10 },
      { currency: 'CAD', fuelAveragesAvailable: false },
    ],
    vehicle: { fuelUnitDetail: { key: 'us_gallon' } },
    economyTotals: totals,
    averageFuelEconomy: '30.0 MPG (US)',
    formatCurrency: jest.fn((value, code) => code + ' ' + value),
    $t: key => key,
  }
  const summary = Vehicle.computed.summaryObject.call(vm)
  expect(summary).toHaveLength(2)
  for (const group of summary) {
    expect(group).toHaveLength(8)
    expect(group.slice(4).map(item => item.label)).toEqual([
      'avgfillupexpense', 'avgfillupqty', 'avgfuelcost', 'economy.average',
    ])
    expect(group[7]).toMatchObject({ value: '30.0 MPG (US)', testId: 'average-fuel-economy' })
  }
  vm.economyTotals = null
  vm.averageFuelEconomy = '—'
  expect(Vehicle.computed.summaryObject.call(vm)[0][7].value).toBe('—')
})
