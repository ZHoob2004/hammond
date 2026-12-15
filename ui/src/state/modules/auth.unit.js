import axios from 'axios'
import { actions, getters, mutations } from './auth'

jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), defaults: { headers: { common: {} } } }))

beforeEach(() => { jest.clearAllMocks(); localStorage.clear() })

it('loads system initialization state without trusting local storage', async () => {
  const result = { initialized: true }
  axios.get.mockResolvedValue({ data: result })
  const state = { initialized: null }
  const commit = jest.fn((name, value) => mutations[name](state, value))
  expect(await actions.systemInitialized({ commit, state })).toEqual(result)
  expect(axios.get).toHaveBeenCalledWith('/api/system/status')
  expect(localStorage.getItem('system.initialized')).toBeNull()
  expect(getters.isInitialized(state)).toBe(true)
  expect(getters.isInitialized({ initialized: { initialized: false } })).toBe(false)
})

it('validates an existing session rather than logging in again', async () => {
  const dispatch = jest.fn().mockResolvedValue({ sessionId: 'cache-id' })
  expect(await actions.logIn({ getters: { loggedIn: true }, dispatch })).toEqual({ sessionId: 'cache-id' })
  expect(dispatch).toHaveBeenCalledWith('validate')
  expect(axios.post).not.toHaveBeenCalled()
})

it('removes legacy storage and sets the browser CSRF header', () => {
  localStorage.setItem('auth.currentUser', JSON.stringify({ token: 'obsolete' }))
  localStorage.setItem('system.initialized', JSON.stringify({ initialized: true }))
  axios.defaults.headers.common.Authorization = 'obsolete'
  actions.init()
  expect(axios.defaults.headers.common.Authorization).toBeUndefined()
  expect(axios.defaults.headers.common['X-Hammond-CSRF']).toBe('1')
  expect(localStorage.getItem('auth.currentUser')).toBeNull()
  expect(localStorage.getItem('system.initialized')).toBeNull()
})

it('requires the server to confirm browser logout', async () => {
  const state = { currentUser: { sessionId: 'cache-id' } }
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  axios.post.mockResolvedValue({ data: null })
  await actions.logOut({ commit })
  expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
  expect(getters.loggedIn(state)).toBe(false)
  expect(axios.post).toHaveBeenCalledWith('/api/auth/browser/logout', {})
  axios.post.mockRejectedValue(new Error('offline'))
  await expect(actions.logOut({ commit })).rejects.toThrow('offline')
})
