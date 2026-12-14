import axios from 'axios'
import { actions, mutations, getters } from './auth'

jest.mock('axios', () => ({
  post: jest.fn(),
  get: jest.fn(),
  defaults: { headers: { common: {} } },
}))

const user = {
  name: 'Example user', email: 'admin@example.test', role: 'ADMIN',
  token: 'example-access-token', refreshToken: 'example-refresh-token',
}

describe('current authentication API contract', () => {
  beforeEach(() => {
    jest.clearAllMocks()
    localStorage.clear()
    axios.defaults.headers.common.Authorization = ''
  })

  it('posts email/password to /api/login and commits the returned user', async () => {
    axios.post.mockResolvedValue({ data: user })
    const commit = jest.fn()
    const dispatch = jest.fn()
    const result = await actions.logIn(
      { commit, dispatch, getters: { loggedIn: false } },
      { username: user.email, password: 'test-password' }
    )
    expect(axios.post).toHaveBeenCalledWith('/api/login', { email: user.email, password: 'test-password' })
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

  it('refreshes through the current API using the refresh token', async () => {
    const refreshed = { ...user, token: 'new-token' }
    axios.post.mockResolvedValue({ data: refreshed })
    const commit = jest.fn()
    expect(await actions.validate({ state: { currentUser: user }, commit })).toEqual(refreshed)
    expect(axios.post).toHaveBeenCalledWith('/api/refresh', { refreshToken: user.refreshToken })
    expect(commit).toHaveBeenCalledWith('SET_CURRENT_USER', refreshed)
  })

  it('clears invalid sessions and avoids refreshing absent sessions', async () => {
    const commit = jest.fn()
    expect(await actions.validate({ state: { currentUser: null }, commit })).toBeNull()
    expect(axios.post).not.toHaveBeenCalled()
    axios.post.mockRejectedValue(new Error('Unauthorized'))
    await actions.validate({ state: { currentUser: user }, commit })
    expect(commit).toHaveBeenCalledWith('SET_CURRENT_USER', null)
    expect(commit).toHaveBeenCalledWith('users/CACHE_MY_USER', null, { root: true })
  })

  it('persists and removes user state and the authorization header', () => {
    const state = { currentUser: null }
    mutations.SET_CURRENT_USER(state, user)
    expect(getters.loggedIn(state)).toBe(true)
    expect(JSON.parse(localStorage.getItem('auth.currentUser'))).toEqual(user)
    expect(axios.defaults.headers.common.Authorization).toBe(user.token)
    mutations.SET_CURRENT_USER(state, null)
    expect(getters.loggedIn(state)).toBe(false)
    expect(JSON.parse(localStorage.getItem('auth.currentUser'))).toBeNull()
    expect(axios.defaults.headers.common.Authorization).toBe('')
  })
})
