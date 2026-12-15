import axios from 'axios'
import { actions, mutations, getters } from './auth'

jest.mock('axios', () => ({
  post: jest.fn(),
  get: jest.fn(),
  defaults: { headers: { common: {} } },
}))

const user = {
  name: 'Example user', email: 'admin@example.test', role: 'ADMIN', sessionId: 'cache-id',
}

describe('cookie-based browser authentication', () => {
  beforeEach(() => {
    jest.clearAllMocks()
    localStorage.clear()
    delete axios.defaults.headers.common.Authorization
  })

  it('posts credentials to browser login and loads account resources', async () => {
    axios.post.mockResolvedValue({ data: user })
    const commit = jest.fn()
    const dispatch = jest.fn()
    const result = await actions.logIn(
      { commit, dispatch, getters: { loggedIn: false } },
      { username: user.email, password: 'test-password' }
    )
    expect(axios.post).toHaveBeenCalledWith('/api/auth/browser/login', { email: user.email, password: 'test-password' })
    expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
    expect(commit).toHaveBeenCalledWith('SET_CURRENT_USER', user)
    expect(dispatch).toHaveBeenCalledWith('vehicles/fetchMasters', null, { root: true })
    expect(result).toEqual(user)
  })

  it('does not establish a session on rejected credentials', async () => {
    axios.post.mockRejectedValue(new Error('Forbidden'))
    const commit = jest.fn()
    await expect(actions.logIn({ commit, dispatch: jest.fn(), getters: { loggedIn: false } }, {
      username: user.email, password: 'incorrect'
    })).rejects.toThrow('Forbidden')
    expect(commit).not.toHaveBeenCalled()
  })

  it('validates a session after full reload without JavaScript credentials', async () => {
    const state = { currentUser: null, revision: 0 }
    axios.post.mockResolvedValue({ data: user })
    const commit = jest.fn((name, value) => { if (mutations[name]) mutations[name](state, value) })
    expect(await actions.validate({ state, commit, dispatch: jest.fn() })).toEqual(user)
    expect(axios.post).toHaveBeenCalledWith('/api/auth/browser/session', {})
    expect(commit).toHaveBeenCalledWith('SET_CURRENT_USER', user)
    expect(state.currentUser).toEqual(user)
  })

  it('clears invalid sessions and account caches', async () => {
    const commit = jest.fn()
    axios.post.mockRejectedValue(new Error('Unauthorized'))
    expect(await actions.validate({ state: { currentUser: user }, commit })).toBeNull()
    expect(commit).toHaveBeenCalledWith('SET_CURRENT_USER', null)
    expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
  })

  it('keeps only profile metadata in memory, even if a response contains credentials', () => {
    const state = { currentUser: null }
    mutations.SET_CURRENT_USER(state, { ...user, token: 'unexpected-token', refreshToken: 'unexpected-refresh' })
    expect(getters.loggedIn(state)).toBe(true)
    expect(state.currentUser).toEqual(user)
    expect(localStorage.getItem('auth.currentUser')).toBeNull()
    expect(axios.defaults.headers.common.Authorization).toBeUndefined()
    mutations.SET_CURRENT_USER(state, null)
    expect(getters.loggedIn(state)).toBe(false)
  })
})
