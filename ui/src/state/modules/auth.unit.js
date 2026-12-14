import axios from 'axios'
import { actions, getters, mutations } from './auth'

jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), defaults: { headers: { common: {} } } }))

beforeEach(() => { jest.clearAllMocks(); localStorage.clear() })

it('loads system initialization state and persists it', async () => {
  const result = { initialized: true }
  axios.get.mockResolvedValue({ data: result })
  const state = { initialized: null }
  const commit = jest.fn((name, value) => mutations[name](state, value))
  expect(await actions.systemInitialized({ commit, state })).toEqual(result)
  expect(axios.get).toHaveBeenCalledWith('/api/system/status')
  expect(JSON.parse(localStorage.getItem('system.initialized'))).toEqual(result)
  expect(getters.isInitialized(state)).toBe(true)
  expect(getters.isInitialized({ initialized: { initialized: false } })).toBe(false)
})

it('validates an existing session rather than logging in again', async () => {
  const dispatch = jest.fn().mockResolvedValue({ token: 'new-token' })
  expect(await actions.logIn({ getters: { loggedIn: true }, dispatch })).toEqual({ token: 'new-token' })
  expect(dispatch).toHaveBeenCalledWith('validate')
  expect(axios.post).not.toHaveBeenCalled()
})

it('initializes auth headers and checks setup and session state', () => {
  const dispatch = jest.fn()
  actions.init({ state: { currentUser: { token: 'example' } }, dispatch })
  expect(axios.defaults.headers.common.Authorization).toBe('example')
  expect(dispatch.mock.calls).toEqual([['systemInitialized'], ['validate']])
})

it('logs out by clearing the current session', () => {
  const state = { currentUser: { token: 'example' } }
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  actions.logOut({ commit })
  expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
  expect(getters.loggedIn(state)).toBe(false)
  expect(axios.defaults.headers.common.Authorization).toBe('')
  expect(JSON.parse(localStorage.getItem('auth.currentUser'))).toBeNull()
})
