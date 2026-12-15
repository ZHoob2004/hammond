import axios from 'axios'
import { actions, mutations } from './utils'

jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn() }))

beforeEach(() => jest.clearAllMocks())

it.each([[320, true], [599, true], [600, true], [740, true], [768, true], [769, false], [1440, false]])('classifies viewport width %d', (width, expected) => {
  const old = window.innerWidth
  try {
    window.innerWidth = width
    const state = {}
    expect(actions.checkSize({ commit: (name, value) => mutations[name](state, value) })).toBe(expected)
    expect(state.isMobile).toBe(expected)
  } finally { window.innerWidth = old }
})

it('loads site settings and commits them', async () => {
  const data = { currency: 'USD', distanceUnit: 0 }
  axios.get.mockResolvedValue({ data })
  const commit = jest.fn()
  expect(await actions.getSettings({ commit })).toEqual(data)
  expect(axios.get).toHaveBeenCalledWith('/api/settings')
  expect(commit).toHaveBeenCalledWith('CACHE_SETTINGS', data)
})

it('saves per-user settings and refreshes the account cache', async () => {
  const settings = { currency: 'USD', distanceUnit: 0, dateFormat: 'MM/dd/yyyy' }
  const dispatch = jest.fn().mockResolvedValue({})
  axios.post.mockResolvedValue({ data: {} })
  await actions.saveUserSettings({ dispatch }, { settings })
  expect(axios.post).toHaveBeenCalledWith('/api/me/settings', settings)
  expect(dispatch).toHaveBeenCalledWith('users/forceMe', {}, { root: true })
})
