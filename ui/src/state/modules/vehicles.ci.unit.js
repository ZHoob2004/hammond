import axios from 'axios'
import { actions, getters } from './vehicles'

jest.mock('axios', () => ({ get: jest.fn(), delete: jest.fn(), post: jest.fn() }))

describe('current vehicle API contract', () => {
  beforeEach(() => jest.clearAllMocks())
  it('fetches a user vehicle list and caches it', async () => {
    const vehicles = [{ id: 'example', nickname: 'Example sedan' }]
    axios.get.mockResolvedValue({ data: vehicles })
    const commit = jest.fn()
    expect(await actions.fetchVehicles({ commit })).toEqual(vehicles)
    expect(axios.get).toHaveBeenCalledWith('/api/me/vehicles')
    expect(commit).toHaveBeenCalledWith('CACHE_VEHICLE', vehicles)
  })
  it('refreshes a vehicle history rather than returning a stale list entry', async () => {
    const vehicle = { id: 'example', fillups: [{ id: 'new-fillup' }] }
    axios.get.mockResolvedValue({ data: vehicle })
    expect(await actions.fetchVehicleById({ state: { vehicles: [{ id: 'example', fillups: [] }] } }, { vehicleId: 'example' })).toEqual(vehicle)
    expect(axios.get).toHaveBeenCalledWith('/api/vehicles/example')
  })
  it('retains the time component when loading a fillup for editing', async () => {
    axios.get.mockResolvedValue({ data: { id: 'entry', date: '2024-01-15T17:30:00Z' } })
    const entry = await actions.fetchFillupById({}, { vehicleId: 'example', fillupId: 'entry' })
    expect(entry.date.toISOString()).toBe('2024-01-15T17:30:00.000Z')
    expect(axios.get).toHaveBeenCalledWith('/api/vehicles/example/fillups/entry')
  })
  it('distinguishes processed and unprocessed quick entries', () => {
    const state = { quickEntries: [{ id: 'open', processDate: null }, { id: 'done', processDate: '2024-01-15' }] }
    expect(getters.unprocessedQuickEntries(state)).toEqual([state.quickEntries[0]])
    expect(getters.processedQuickEntries(state)).toEqual([state.quickEntries[1]])
  })
})
