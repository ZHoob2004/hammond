import axios from 'axios'
import { actions, mutations } from './auth'
import { actions as vehicles, mutations as vehicleMutations } from './vehicles'

jest.mock('axios', () => ({
  post: jest.fn(), get: jest.fn(), defaults: { headers: { common: {} } },
}))

const account = { email: 'owner@example.test', token: 'access', refreshToken: 'refresh' }

beforeEach(() => {
  jest.clearAllMocks()
  localStorage.clear()
})

it('clears the local session and revokes the refresh credential on logout', async () => {
  const state = { currentUser: account }
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  axios.post.mockResolvedValueOnce({ data: null })
  await actions.logOut({ state, commit })
  expect(axios.post).toHaveBeenCalledWith('/api/logout', { refreshToken: 'refresh' })
  expect(state.currentUser).toBeNull()
  expect(commit).toHaveBeenCalledWith('vehicles/CLEAR_ACCOUNT_CACHE', null, { root: true })
})

it('ignores a refresh response arriving after logout or account switch', async () => {
  const state = { currentUser: account }
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  let resolve
  axios.post.mockImplementationOnce(() => new Promise(r => { resolve = r }))
  const pending = actions.validate({ state, commit })
  state.currentUser = { ...account, refreshToken: 'different-session' }
  resolve({ data: { ...account, token: 'new-access' } })
  expect(await pending).toBeNull()
  expect(commit).not.toHaveBeenCalled()
  expect(state.currentUser.refreshToken).toBe('different-session')
})

it('discards private list responses arriving after session change', async () => {
  const rootState = { auth: { currentUser: account } }
  const commit = jest.fn()
  const state = { vehicles: [], quickEntries: [], vehicleStats: new Map() }
  let resolve
  axios.get.mockImplementationOnce(() => new Promise(r => { resolve = r }))
  const pending = vehicles.fetchVehicles({ state, commit, rootState })
  rootState.auth.currentUser = null
  resolve({ data: [{ id: 'private' }] })
  expect(await pending).toEqual([])
  expect(commit).not.toHaveBeenCalled()
  state.vehicles = [{ id: 'private' }]
  state.quickEntries = [{ id: 'receipt' }]
  state.vehicleStats.set('private', [])
  vehicleMutations.CLEAR_ACCOUNT_CACHE(state)
  expect(state.vehicles).toEqual([])
  expect(state.quickEntries).toEqual([])
  expect(state.vehicleStats.size).toBe(0)
})
