import axios from 'axios'
import MileageChart from './mileageChart.vue'
import { buildMileageChart } from '@utils/mileage-chart'

jest.mock('axios', () => ({ get: jest.fn() }))

const rows = [
  { date: '2024-01-16T08:00:00Z', odoReading: 1800, distanceUnit: 1, mileage: 32 },
  { date: '2024-01-15T08:00:00Z', odoReading: 1000, distanceUnit: 0, mileage: 30 },
  { date: '2024-01-15T16:00:00Z', odoReading: 1050, distanceUnit: 0, mileage: 0 },
]

it.each([['mpg', 'MPG (US)'], ['km_litre', 'km/L'], ['litre_100km', 'L/100km']])('plots %s on a true distance axis', (mileageOption, label) => {
  const { data, options } = buildMileageChart(rows, mileageOption, 'distance', 0)
  const dataset = data.datasets[0]
  expect(dataset.label).toBe('Mileage (' + label + ')')
  expect(dataset.data.map(p => p.x)).toEqual([1000, 1050, 1800 / 1.609344])
  expect(dataset.data.map(p => p.y)).toEqual([30, null, 32])
  expect(dataset).toMatchObject({ steppedLine: false, spanGaps: false, fill: false })
  expect(options.scales.xAxes[0]).toMatchObject({ type: 'linear', scaleLabel: { labelString: 'Odometer (mi)' } })
  expect(options.maintainAspectRatio).toBe(false)
  expect(options.scales.xAxes[0].ticks.callback(1000)).toBe(Number(1000).toLocaleString())
})

it('normalizes to kilometres and supports true time spacing', () => {
  const distance = buildMileageChart(rows, 'mpg', 'distance', 1)
  expect(distance.data.datasets[0].data[0].x).toBeCloseTo(1609.344)
  expect(distance.data.datasets[0].data[2].x).toBe(1800)
  const time = buildMileageChart(rows, 'mpg', 'time', 0)
  const points = time.data.datasets[0].data
  expect(points.map(p => p.x)).toEqual([Date.parse(rows[1].date), Date.parse(rows[2].date), Date.parse(rows[0].date)])
  expect(time.options.scales.xAxes[0].ticks.reverse).toBe(false)
  expect(time.options.scales.xAxes[0].ticks.callback(points[0].x)).toMatch(/Jan/)
  expect(time.options.tooltips.callbacks.title([{ datasetIndex: 0, index: 0 }], time.data)).toMatch(/2024/)
  expect(time.options.tooltips.callbacks.title([], time.data)).toBe('')
})

it('does not connect backwards across an odometer reset or draw invalid readings', () => {
  const data = buildMileageChart([
    { date: '2024-01-01', odoReading: 200, distanceUnit: 0, mileage: 20 },
    { date: '2024-01-02', odoReading: 10, distanceUnit: 0, mileage: 25 },
    { date: '2024-01-03', odoReading: 20, distanceUnit: 0, mileage: Infinity },
    { date: '2024-01-04', odoReading: 30, distanceUnit: 9, mileage: 10 },
    { date: 'invalid', odoReading: 10, distanceUnit: 0, mileage: 30 },
    { date: '2024-01-05', odoReading: -1, distanceUnit: 0, mileage: 30 },
  ], 'other', 'distance', 0).data.datasets[0].data
  expect(data.map(({ x, y }) => [x, y])).toEqual([[200,20], [10,null], [10,25], [20,null]])
})

it('renders the selected chart and redraws on axis or unit changes', () => {
  const vm = { chartData: rows, mileageOption: 'mpg', axis: 'time', distanceUnit: 0, renderChart: jest.fn() }
  MileageChart.methods.showChart.call(vm)
  expect(vm.renderChart.mock.calls[0][0].datasets[0].data[0].x).toBe(Date.parse(rows[1].date))
  vm.showChart = jest.fn()
  MileageChart.watch.axis.call(vm)
  MileageChart.watch.distanceUnit.call(vm)
  expect(vm.showChart).toHaveBeenCalledTimes(2)
  expect(MileageChart.computed.distanceUnit.call({user:{distanceUnit:1}})).toBe(1)
  expect(MileageChart.computed.distanceUnit.call({user:{distanceUnit:0}})).toBe(0)
})

it('fetches once per stable query and ignores out-of-order responses', async () => {
  let resolveOld
  axios.get.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve })).mockResolvedValueOnce({ data: rows })
  const since = new Date('2024-01-01T00:00:00Z')
  const vm = { vehicle: { id: 'vehicle' }, since, mileageOption: 'mpg', requestSerial: 0, showChart: jest.fn() }
  const old = MileageChart.methods.fetchMileage.call(vm)
  vm.mileageOption = 'km_litre'
  await MileageChart.methods.fetchMileage.call(vm)
  expect(axios.get).toHaveBeenLastCalledWith('/api/vehicles/vehicle/mileage', { params: { since, mileageOption: 'km_litre' } })
  resolveOld({ data: [] })
  await old
  expect(vm.chartData).toEqual(rows)
  expect(vm.showChart).toHaveBeenCalledTimes(1)
  expect(MileageChart.computed.requestKey.call(vm)).toBe('vehicle|' + since.getTime() + '|km_litre')
  vm.fetchMileage = jest.fn()
  MileageChart.watch.requestKey.call(vm)
  expect(vm.fetchMileage).toHaveBeenCalledTimes(1)
})

it('handles an empty/error response and invalidates outstanding requests on destruction', async () => {
  const vm = { vehicle:{ id:'vehicle' }, since:new Date(), mileageOption:'mpg', requestSerial:0, showChart:jest.fn() }
  axios.get.mockResolvedValueOnce({data:null})
  await MileageChart.methods.fetchMileage.call(vm)
  expect(vm.chartData).toEqual([])
  const log = jest.spyOn(console, 'log').mockImplementation(() => {})
  axios.get.mockRejectedValueOnce(new Error('offline'))
  await MileageChart.methods.fetchMileage.call(vm)
  expect(vm.chartData).toEqual([])
  expect(vm.showChart).toHaveBeenCalledTimes(2)
  log.mockRestore()
  MileageChart.beforeDestroy.call(vm)
  expect(vm.requestSerial).toBe(3)
})
