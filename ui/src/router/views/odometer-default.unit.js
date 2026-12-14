import Fillup from './createFillup.vue'
import Expense from './createExpense.vue'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))
jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), put: jest.fn() }))

it.each([[Fillup, 'fillup', 'getEmptyFillup'], [Expense, 'expense', 'getEmptyExpense']])('defaults new records from both histories and updates on vehicle changes', (view, kind, method) => {
  const vehicle = { id: 'first', fuelUnit: 2, fillups: [{date:'2024-01-01',odoReading:100,distanceUnit:0}], expenses: [{date:'2024-01-02',odoReading:120,distanceUnit:0}] }
  const vm = { selectedVehicle: vehicle, me: { distanceUnit: 0 }, [kind]: {}, [kind+'Model']: {}, fetchVehicleUsers:jest.fn(), fetchVehicleFuelSubTypes:jest.fn(), refreshOdometerDefault:jest.fn() }
  expect(view.methods[method].call(vm)).toMatchObject({odoReading:120,distanceUnit:0})
  const next = {id:'second',distanceUnit:1,fillups:[{date:'2024-01-02',odoReading:200,distanceUnit:0}]}
  view.watch.selectedVehicle.call(vm,next,vehicle)
  expect(vm[kind+'Model']).toMatchObject({odoReading:322,distanceUnit:1})
  expect(vm.fetchVehicleUsers).toHaveBeenCalledTimes(1)
  expect(vm.refreshOdometerDefault).toHaveBeenCalledTimes(1)
  vm[kind].id = 'existing'
  view.watch.selectedVehicle.call(vm,vehicle,next)
  expect(vm[kind+'Model']).toMatchObject({odoReading:322,distanceUnit:1})
  delete vm[kind].id
  view.watch.selectedVehicle.call(vm,null,next)
  view.watch.selectedVehicle.call(vm,next,next)
  expect(vm.fetchVehicleUsers).toHaveBeenCalledTimes(1)
})
