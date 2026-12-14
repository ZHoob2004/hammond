import { distanceUnitKey, vehicleDistanceUnit } from './distance-unit'
import Chart from '@components/mileageChart.vue'
import CreateVehicle from '@views/createVehicle.vue'

jest.mock('axios', () => ({get:jest.fn(),post:jest.fn()}))
jest.mock('@state/store', () => ({__esModule:true,default:{dispatch:jest.fn()}}))

it('resolves miles (zero), kilometres, and legacy null independently of account defaults', () => {
  expect(vehicleDistanceUnit({distanceUnit:0},{distanceUnit:1})).toBe(0)
  expect(vehicleDistanceUnit({distanceUnit:1},{distanceUnit:0})).toBe(1)
  expect(vehicleDistanceUnit({distanceUnit:null},{distanceUnit:1})).toBe(1)
  expect(vehicleDistanceUnit({},{})).toBe(0)
  expect(distanceUnitKey(0)).toBe('miles')
  expect(distanceUnitKey(1)).toBe('kilometers')
  expect(distanceUnitKey(null)).toBeNull()
  expect(Chart.computed.distanceUnit.call({vehicle:{distanceUnit:0},user:{distanceUnit:1}})).toBe(0)
  expect(CreateVehicle.methods.getEmptyVehicle().distanceUnit).toBeNull()
  expect(CreateVehicle.methods.getEmptyVehicle({id:'v',distanceUnit:0}).distanceUnit).toBe(0)
  expect(CreateVehicle.methods.getEmptyVehicle({id:'v',distanceUnit:null}).distanceUnit).toBeNull()
})
