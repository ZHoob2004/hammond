import Home from './home.vue'
import { mountView } from '../../../tests/unit/helpers'

jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn() }))
jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn() } }))

const mountHome = vehicles => mountView(Home, {
  propsData: { user: { name: 'Example driver' } },
  modules: {
    users: { state: { me: { currency: 'USD', distanceUnitDetail: { key: 'miles' } } } },
    vehicles: { state: { vehicles }, getters: { unprocessedQuickEntries: () => [] } },
    utils: { state: { isMobile: false } },
  },
  stubs: { CreateQuickEntry: true, StatsWidget: true },
})

it('renders the vehicle heading and empty vehicle list', () => {
  const wrapper = mountHome([])
  expect(wrapper.text()).toContain('Your Vehicles')
  expect(wrapper.vm.chunkedVehicles).toEqual([])
  wrapper.destroy()
})

it('groups vehicles into rows of three', () => {
  const vehicles = Array.from({ length: 4 }, (_, i) => ({ id: String(i), nickname: 'Car '+i, registration: 'TEST', fillups: [] }))
  const wrapper = mountHome(vehicles)
  expect(wrapper.vm.chunkedVehicles.map(row => row.length)).toEqual([3, 1])
  expect(wrapper.vm.formatCurrency(35)).toContain('35.00')
  wrapper.destroy()
})
