import axios from 'axios'
import { actions, mutations } from './users'

jest.mock('axios', () => ({ get: jest.fn() }))
const user = { id: 'test-user', email: 'admin@example.test', name: 'Example user', currency: 'USD' }

beforeEach(() => jest.resetAllMocks())

it('returns a cached current account without fetching it again', async () => {
  expect(await actions.me({ state: { me: user }, commit: jest.fn() })).toEqual(user)
  expect(axios.get).not.toHaveBeenCalled()
})

it.each(['me','forceMe'])('fetches account details via %s', async action => {
  axios.get.mockResolvedValue({ data: user })
  const state = { me: action === 'me' ? null : { id: 'old' } }
  const commit = jest.fn((name, value) => mutations[name](state, value))
  expect(await actions[action]({ state, commit })).toEqual(user)
  expect(axios.get).toHaveBeenCalledWith('/api/me')
  expect(state.me).toEqual(user)
})

it('clears cached account information on unauthorized responses', async () => {
  axios.get.mockRejectedValue({ response: { status: 401 } })
  const commit = jest.fn()
  expect(await actions.forceMe({ state: { me: user }, commit })).toBeNull()
  expect(commit).toHaveBeenCalledWith('CACHE_MY_USER', null)
})

it('lists users through the current API', async () => {
  axios.get.mockResolvedValue({ data: [user] })
  expect(await actions.users()).toEqual([user])
  expect(axios.get).toHaveBeenCalledWith('/api/users')
})

it('only fetches current account at initialization when signed in', () => {
  const dispatch = jest.fn()
  actions.init({ dispatch, rootState: { auth: { currentUser: null } } })
  expect(dispatch).not.toHaveBeenCalled()
  actions.init({ dispatch, rootState: { auth: { currentUser: user } } })
  expect(dispatch).toHaveBeenCalledWith('me')
})
