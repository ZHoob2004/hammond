import axios from 'axios'
import MileageChart from './mileageChart.vue'
import { flush } from '../../tests/unit/helpers'

jest.mock('axios', () => ({ get: jest.fn() }))

it.each([['mpg','mpg'], ['km_litre','km/L'], ['litre_100km','L/100km']])('maps %s to a labeled chart dataset', (mileageOption, label) => {
  const renderChart = jest.fn()
  MileageChart.methods.showChart.call({
    mileageOption, renderChart,
    chartData: [{ date: '2024-01-15T08:00:00Z', mileage: 30 }, { date: '2024-01-16T08:00:00Z', mileage: 32 }],
  })
  const [data] = renderChart.mock.calls[0]
  expect(data.labels).toEqual(['2024-01-15','2024-01-16'])
  expect(data.datasets[0]).toMatchObject({ label: 'Mileage ('+label+')', data: [30,32] })
})

it('fetches the selected report for the vehicle and date range', async () => {
  const data = [{ date: '2024-01-15T08:00:00Z', mileage: 30 }]
  const since = new Date('2024-01-01T00:00:00Z')
  axios.get.mockResolvedValue({ data })
  const vm = { vehicle: { id: 'vehicle' }, since, mileageOption: 'mpg', showChart: jest.fn() }
  MileageChart.methods.fetchMileage.call(vm)
  await flush()
  expect(axios.get).toHaveBeenCalledWith('/api/vehicles/vehicle/mileage', { params: { since, mileageOption: 'mpg' } })
  expect(vm.chartData).toEqual(data)
  expect(vm.showChart).toHaveBeenCalledTimes(1)
})
