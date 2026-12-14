import BulkUnits from './bulkUnits.vue'
import axios from 'axios'
import store from '@state/store'

jest.mock('axios', () => ({ post: jest.fn(), get: jest.fn() }))
jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))

const rows = [
  { key: 'fillup:1', kind: 'fillup' },
  { key: 'expense:2', kind: 'expense' },
]
function makeVM(query = {}) {
  const vm = { ...BulkUnits.data.call({ $route: { query } }), vehicle: { id: 'vehicle' }, $t: key => key }
  for (const [name, method] of Object.entries(BulkUnits.methods)) vm[name] = method.bind(vm)
  for (const [name, getter] of Object.entries(BulkUnits.computed)) {
    Object.defineProperty(vm, name, { get: getter.bind(vm) })
  }
  return vm
}

beforeEach(() => {
  jest.clearAllMocks()
  store.dispatch.mockResolvedValue(null)
})

it('requires a current preview, selection and explicit confirmation, then refreshes history', async () => {
  const vm = makeVM({ kind: 'odometer' })
  expect(vm.canApply).toBeFalsy()
  axios.post.mockResolvedValueOnce({ data: { rows, previewToken: 'token', fillupCount: 1, expenseCount: 1 } })
  await vm.preview()
  expect(axios.post).toHaveBeenCalledWith('/api/vehicles/vehicle/bulk-units/preview', vm.filters)
  expect(vm.selectedKeys).toEqual(['fillup:1', 'expense:2'])
  expect(vm.canApply).toBeFalsy()
  vm.selectAll(false)
  expect(vm.selectedCounts).toEqual({ fillupCount: 0, expenseCount: 0 })
  vm.selectAll(true)
  vm.selectedKeys = ['expense:2']
  vm.confirmed = true
  expect(vm.canApply).toBe(true)
  axios.post.mockResolvedValueOnce({ data: { fillupCount: 0, expenseCount: 1 } })
  await vm.apply()
  expect(axios.post).toHaveBeenLastCalledWith('/api/vehicles/vehicle/bulk-units/apply', {
    ...vm.filters, previewToken: 'token', selectedKeys: ['expense:2'],
  })
  expect(vm.result).toEqual({ fillupCount: 0, expenseCount: 1 })
  expect(vm.previewResult).toBeNull()
  expect(vm.confirmed).toBe(false)
  expect(store.dispatch).toHaveBeenCalledWith('vehicles/fetchVehicles')
  expect(store.dispatch).toHaveBeenCalledWith('vehicles/fetchStatsByVehicleId', { vehicleId: 'vehicle', force: true })
})

it('invalidates previews on filter or selection changes and reports stale confirmation errors', async () => {
  const vm = makeVM()
  const data = { rows, previewToken: 'token' }
  axios.post.mockResolvedValueOnce({ data })
  await vm.preview()
  vm.confirmed = true
  BulkUnits.watch.selectedKeys.call(vm)
  expect(vm.confirmed).toBe(false)
  vm.confirmed = true
  vm.filters.fromDate = '2024-01-01'
  expect(vm.canApply).toBe(false)
  BulkUnits.watch.filters.handler.call(vm)
  expect(vm.previewResult).toBeNull()
  axios.post.mockResolvedValueOnce({ data })
  await vm.preview()
  vm.confirmed = true
  axios.post.mockRejectedValueOnce({ response: { data: { errors: { bulkUnits: 'history changed' } } } })
  await vm.apply()
  expect(vm.error).toBe('history changed')
  expect(vm.previewResult).toBeNull()
  expect(vm.busy).toBe(false)
  expect(store.dispatch).not.toHaveBeenCalled()
})

it('rejects incompatible conversion choices, ignores stale preview results and preserves dates on mode change', async () => {
  const vm = makeVM({ kind: 'fuel', mode: 'relabel', from: '4', to: '2' })
  vm.filters.fromDate = '2024-01-01'
  vm.filters.mode = 'convert'
  vm.changeMode()
  expect(vm.filters).toMatchObject({ mode: 'convert', fromUnit: 1, toUnit: 2, fromDate: '2024-01-01' })
  vm.filters.toUnit = vm.filters.fromUnit
  await vm.preview()
  expect(axios.post).not.toHaveBeenCalled()
  vm.filters.toUnit = 2
  let finish
  axios.post.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const pending = vm.preview()
  vm.filters.toDate = '2024-01-02'
  finish({ data: { rows, previewToken: 'old' } })
  await pending
  expect(vm.previewResult).toBeNull()
  expect(vm.busy).toBe(false)
  expect(vm.unitLabel(1)).toBe('unit.long.gallon')
  expect(vm.displayDate('2024-01-01T01:02:03Z')).toBe('2024-01-01 01:02:03')
})
