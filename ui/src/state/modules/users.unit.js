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


it('does not reuse another account or accept a response after account switching', async () => {
  const rootState = {auth:{currentUser:{email:'second@example.test'}}}
  const state = {me:user}
  const second = {email:'second@example.test',fuelEconomyFormat:'mpg'}
  const commit = jest.fn((name,value) => mutations[name](state,value))
  axios.get.mockResolvedValueOnce({data:second})
  expect(await actions.me({state,rootState,commit})).toEqual(second)
  let finish
  axios.get.mockReturnValueOnce(new Promise(resolve => { finish=resolve }))
  const pending=actions.forceMe({state,rootState,commit})
  rootState.auth.currentUser={email:'third@example.test'}
  finish({data:second})
  expect(await pending).toBeNull()
  expect(commit).toHaveBeenCalledTimes(1)
  rootState.auth.currentUser=null
  expect(await actions.me({state,rootState,commit})).toBeNull()
  expect(axios.get).toHaveBeenCalledTimes(2)
})
