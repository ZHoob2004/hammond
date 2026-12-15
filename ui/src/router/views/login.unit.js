import Login from './login.vue'
import axios from 'axios'
import store from '@state/store'
import { mountView, flush } from '../../../tests/unit/helpers'

jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn() }))

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn() } }))

function create({ logIn, redirectFrom } = {}) {
  const push = jest.fn()
  const wrapper = mountView(Login, {
    modules: { auth: { actions: { logIn } } },
    mocks: { $router: { push }, $route: { query: redirectFrom ? { redirectFrom } : {} } },
  })
  return { wrapper, push }
}

beforeEach(() => {
  store.dispatch.mockReset().mockResolvedValue({ id: 'test-user' })
  axios.get.mockReset().mockResolvedValue({ data: { enabled: false } })
  axios.post.mockReset()
})

it.each([[undefined, { name: 'home' }], ['/settings?example=1', '/settings?example=1']])('redirects after a successful login (%s)', async (redirectFrom, destination) => {
  const logIn = jest.fn().mockResolvedValue({ token: 'test-token' })
  const { wrapper, push } = create({ logIn, redirectFrom })
  await wrapper.setData({ username: 'admin@example.test', password: 'test-password' })
  await wrapper.vm.tryToLogIn()
  await flush()
  expect(logIn).toHaveBeenCalledWith(expect.any(Object), { username: 'admin@example.test', password: 'test-password' })
  expect(store.dispatch).toHaveBeenCalledWith('users/me')
  expect(push).toHaveBeenCalledWith(destination)
  expect(wrapper.vm.tryingToLogIn).toBe(false)
  wrapper.destroy()
})

it('renders the API login error and does not navigate', async () => {
  const error = { response: { data: { errors: { login: 'Invalid password' } } } }
  const { wrapper, push } = create({ logIn: jest.fn().mockRejectedValue(error) })
  await wrapper.vm.tryToLogIn()
  await flush()
  await wrapper.vm.$nextTick()
  expect(wrapper.text()).toContain('Invalid password')
  expect(wrapper.vm.tryingToLogIn).toBe(false)
  expect(push).not.toHaveBeenCalled()
  expect(store.dispatch).not.toHaveBeenCalled()
  wrapper.destroy()
})

it('shows the provider sign-in control only when OIDC is configured', async () => {
  axios.get.mockResolvedValueOnce({ data: { enabled: true, label: 'Authelia' } })
  const { wrapper } = create({ logIn: jest.fn() })
  await flush()
  expect(axios.get).toHaveBeenCalledWith('/api/auth/oidc/config')
  expect(wrapper.text()).toContain('Sign in with Authelia')
  axios.post.mockRejectedValueOnce(new Error('Provider unavailable'))
  await wrapper.vm.startOIDC()
  expect(axios.post).toHaveBeenCalledWith('/api/auth/oidc/start', { returnTo: '/' })
  expect(wrapper.vm.oidcPending).toBe(false)
  expect(wrapper.vm.errorMessage).toContain('unavailable')
  wrapper.destroy()
})

it('offers explicit local-password linking instead of OIDC on an asserted proxy route', async () => {
  axios.get
    .mockResolvedValueOnce({ data: { enabled: true, label: 'Authelia' } })
    .mockResolvedValueOnce({ data: { enabled: true, asserted: true } })
  const { wrapper } = create({ logIn: jest.fn() })
  await flush()
  expect(axios.get).toHaveBeenCalledWith('/api/auth/proxy/config')
  expect(wrapper.text()).toContain('Link proxy account')
  expect(wrapper.text()).not.toContain('Sign in with Authelia')
  wrapper.destroy()
})
