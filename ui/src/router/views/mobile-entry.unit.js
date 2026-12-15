import Fillup from './createFillup.vue'
import Expense from './createExpense.vue'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))
jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), put: jest.fn() }))

it('recalculates totals only on input and preserves fractional price and quantity', () => {
  const vm = { fillupModel: { fuelQuantity: 10.125, perUnitPrice: 3.259, totalAmount: 33 } }
  Fillup.methods.updateTotal.call(vm)
  expect(vm.fillupModel.totalAmount).toBe(33)
  expect(vm.fillupModel.perUnitPrice).toBe(3.259)
  expect(vm.fillupModel.fuelQuantity).toBe(10.125)
  vm.fillupModel.perUnitPrice = null
  Fillup.methods.updateTotal.call(vm)
  expect(vm.fillupModel.totalAmount).toBeNull()
})

it.each([Fillup, Expense])('keeps the selected vehicle available while the vehicle list loads', view => {
  const selectedVehicle = { id: 'selected' }
  const other = { id: 'other' }
  const vm = { selectedVehicle, vehicles: [] }
  expect(view.computed.entryVehicles.call(vm)).toEqual([selectedVehicle])
  vm.vehicles = [other]
  expect(view.computed.entryVehicles.call(vm)).toEqual([selectedVehicle, other])
  vm.vehicles = [other, { ...selectedVehicle }]
  expect(view.computed.entryVehicles.call(vm)).toEqual(vm.vehicles)
  vm.entryVehicles = vm.vehicles
  view.methods.selectVehicle.call(vm, 'other')
  expect(vm.selectedVehicle).toBe(other)
  view.methods.selectVehicle.call(vm, 'missing')
  expect(vm.selectedVehicle).toBe(other)
})
