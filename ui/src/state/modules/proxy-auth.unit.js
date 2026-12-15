import axios from 'axios'
import { actions, mutations } from './auth'

jest.mock('axios', () => ({
  post: jest.fn(), get: jest.fn(), defaults: { headers: { common: {} } },
}))

const proxy = {
  name: 'Proxy user', email: 'proxy@example.test', role: 'USER',
  sessionId: 'proxy_example', authMethod: 'proxy', logoutUrl: 'https://auth.example.test/logout',
}

beforeEach(() => {
  jest.clearAllMocks()
  axios.defaults.headers.common = {}
})

it('establishes proxy identity without a password or stored credentials', async () => {
  const state = { currentUser: null, revision: 0 }
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  const dispatch = jest.fn()
  axios.post.mockResolvedValueOnce({ data: proxy })
  expect(await actions.validate({ state, commit, dispatch })).toEqual(proxy)
  expect(axios.post).toHaveBeenCalledWith('/api/auth/browser/session', {})
  expect(axios.defaults.headers.common['X-Hammond-Session']).toBe(proxy.sessionId)
  expect(axios.defaults.headers.common.Authorization).toBeUndefined()
  expect(state.currentUser).toEqual(proxy)
  expect(dispatch).toHaveBeenCalledWith('users/me', null, { root: true })
})

it('clears the context header and private caches when proxy authentication disappears', async () => {
  const state = { currentUser: null, revision: 0 }
  mutations.SET_CURRENT_USER(state, proxy)
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  axios.post.mockRejectedValueOnce(new Error('Unauthorized'))
  expect(await actions.validate({ state, commit })).toBeNull()
  expect(state.currentUser).toBeNull()
  expect(axios.defaults.headers.common['X-Hammond-Session']).toBeUndefined()
  expect(commit).toHaveBeenCalledWith('vehicles/CLEAR_ACCOUNT_CACHE', null, { root: true })
})

it('discards caches when the trusted proxy changes accounts', async () => {
  const state = { currentUser: null, revision: 0 }
  mutations.SET_CURRENT_USER(state, proxy)
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  const changed = { ...proxy, email: 'other@example.test', sessionId: 'proxy_other' }
  axios.post.mockResolvedValueOnce({ data: changed })
  expect(await actions.validate({ state, commit, dispatch: jest.fn() })).toEqual(changed)
  expect(axios.defaults.headers.common['X-Hammond-Session']).toBe('proxy_other')
  expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
  mutations.SET_CURRENT_USER(state, { email: 'local@example.test', sessionId: 'local' })
  expect(axios.defaults.headers.common['X-Hammond-Session']).toBeUndefined()
})

it('returns the proxy-managed logout result rather than claiming the provider session ended', async () => {
  const state = { currentUser: null, revision: 0 }
  mutations.SET_CURRENT_USER(state, proxy)
  const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
  const data = { proxyManaged: true, logoutUrl: proxy.logoutUrl }
  axios.post.mockResolvedValueOnce({ data })
  expect(await actions.logOut({ commit })).toEqual(data)
  expect(state.currentUser).toBeNull()
  expect(axios.defaults.headers.common['X-Hammond-Session']).toBeUndefined()
})
