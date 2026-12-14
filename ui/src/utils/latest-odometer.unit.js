import { latestOdometer, refreshLatestOdometer, changeEntryDistanceUnit } from './latest-odometer'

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

it('refreshes a stale history but never overwrites input or a different vehicle', async () => {
  const vm = { selectedVehicle: {id:'first'}, model: {odoReading:100}, me:{distanceUnit:0} }
  const data = {fillups:[row(newer,120)]}
  const fetch = jest.fn().mockResolvedValue(data)
  await refreshLatestOdometer(vm,'model',fetch)
  expect(fetch).toHaveBeenCalledWith('first')
  expect(vm.model.odoReading).toBe(120)
  let finish
  const pending = () => new Promise(resolve => { finish = resolve })
  for (const change of [
    () => { vm.model.odoReading = 130 },
    () => { vm.selectedVehicle = {id:'second'} },
    () => { vm.model = {odoReading:140} },
    () => { vm.me.distanceUnit = 1 },
  ]) {
    const promise = refreshLatestOdometer(vm,'model',pending)
    change()
    finish({fillups:[row(newer,999)]})
    await promise
    expect(vm.model.odoReading).not.toBe(999)
  }
  const log = jest.spyOn(console,'log').mockImplementation(() => {})
  await refreshLatestOdometer(vm,'model',() => Promise.reject(new Error('offline')))
  expect(vm.model.odoReading).toBe(140)
  log.mockRestore()
})

it('changes automatic suggestions but does not rewrite manual or edited readings', async () => {
  const vm = { selectedVehicle:{id:'v',fillups:[row(newer,1000)]}, me:{distanceUnit:0},
    model:{odoReading:1000,distanceUnit:0}, odometerSuggestion:1000, refreshOdometerDefault:jest.fn() }
  changeEntryDistanceUnit(vm,'model',1,false)
  expect(vm.model).toEqual({odoReading:1609,distanceUnit:1})
  expect(vm.refreshOdometerDefault).toHaveBeenCalledTimes(1)
  vm.model.odoReading=1700
  changeEntryDistanceUnit(vm,'model',0,false)
  expect(vm.model).toEqual({odoReading:1700,distanceUnit:0})
  changeEntryDistanceUnit(vm,'model',1,true)
  expect(vm.model).toEqual({odoReading:1700,distanceUnit:1})
  changeEntryDistanceUnit(vm,'model',9,false)
  expect(vm.model.distanceUnit).toBe(1)
  const fetch = jest.fn().mockResolvedValue({fillups:[row(newer,1200)]})
  await refreshLatestOdometer(vm,'model',fetch)
  expect(vm.model.odoReading).toBe(1931)
})
