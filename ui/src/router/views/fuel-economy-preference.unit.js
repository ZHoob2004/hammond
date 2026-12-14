import Vehicle from './vehicle.vue'
import Settings from './settings.vue'
import Chart from '@components/mileageChart.vue'
import { fuelEconomyFormat } from '@utils/fuel-economy'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))
jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), put: jest.fn() }))

it.each(['mpg','km_litre','litre_100km'])('preserves a supported account preference: %s', format => {
  const vm = { me: {fuelEconomyFormat:format}, vehicle:{id:'first'}, mileageOverride:null }
  expect(Vehicle.computed.mileageOption.get.call(vm)).toBe(format)
  expect(Chart.computed.effectiveMileageOption.call({user:vm.me,mileageOption:null})).toBe(format)
  expect(Settings.data.call({me:vm.me}).settingsModel.fuelEconomyFormat).toBe(format)
})

it('responds to asynchronous account loading and scopes temporary overrides to the vehicle', () => {
  const vm = { me:null, vehicle:{id:'first'}, mileageOverride:null }
  const option = Vehicle.computed.mileageOption
  expect(option.get.call(vm)).toBe('litre_100km')
  vm.me = {fuelEconomyFormat:'mpg'}
  expect(option.get.call(vm)).toBe('mpg')
  option.set.call(vm,'km_litre')
  expect(option.get.call(vm)).toBe('km_litre')
  expect(vm.me.fuelEconomyFormat).toBe('mpg')
  vm.vehicle = {id:'second'}
  expect(option.get.call(vm)).toBe('mpg')
  expect(Chart.computed.effectiveMileageOption.call({user:vm.me,mileageOption:'km_litre'})).toBe('km_litre')
  for (const invalid of [null,undefined,'','bad']) expect(fuelEconomyFormat(invalid)).toBe('litre_100km')
})

it('loads the account preference into settings without overwriting an unsaved choice', () => {
  const vm = {settingsModel:{fuelEconomyFormat:'litre_100km'}}
  const watcher = Settings.watch['me.fuelEconomyFormat']
  watcher.call(vm,'mpg',undefined)
  expect(vm.settingsModel.fuelEconomyFormat).toBe('mpg')
  vm.settingsModel.fuelEconomyFormat = 'km_litre'
  watcher.call(vm,'litre_100km','mpg')
  expect(vm.settingsModel.fuelEconomyFormat).toBe('km_litre')
})
