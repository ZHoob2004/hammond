import Login from './login.vue'
import store from '@state/store'
import { mountView, flush } from '../../../tests/unit/helpers'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn() } }))

function create({ logIn, redirectFrom } = {}) {
  const push = jest.fn()
  const wrapper = mountView(Login, {
    modules: { auth: { actions: { logIn } } },
    mocks: { $router: { push }, $route: { query: redirectFrom ? { redirectFrom } : {} } },
  })
  return { wrapper, push }
}

beforeEach(() => { store.dispatch.mockReset().mockResolvedValue({ id: 'test-user' }) })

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
