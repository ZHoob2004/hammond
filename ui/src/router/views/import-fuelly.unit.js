import axios from 'axios'
import ImportFuelly from './import-fuelly.vue'
import { flush } from '../../../tests/unit/helpers'

jest.mock('axios', () => ({ post: jest.fn() }))

const create = () => ({
  file: new File(['synthetic csv'], 'fixture.csv', { type: 'text/csv' }),
  tryingToCreate: false, errors: [], $t: key => key,
  $buefy: { toast: { open: jest.fn() } }, $router: { push: jest.fn() },
})

beforeEach(() => { jest.resetAllMocks(); jest.useFakeTimers() })
afterEach(() => jest.useRealTimers())

it('does not import when no file is selected', () => {
  ImportFuelly.methods.importFuelly.call({ file: null })
  expect(axios.post).not.toHaveBeenCalled()
})

it('uploads selected CSV through the current endpoint and navigates on success', async () => {
  const vm = create()
  axios.post.mockResolvedValue({ data: {} })
  ImportFuelly.methods.importFuelly.call(vm)
  expect(axios.post).toHaveBeenCalledWith('/api/import/fuelly', expect.any(FormData))
  expect(axios.post.mock.calls[0][1].get('file').name).toBe('fixture.csv')
  await flush()
  expect(vm.file).toBeNull()
  expect(vm.tryingToCreate).toBe(false)
  jest.runOnlyPendingTimers()
  expect(vm.$router.push).toHaveBeenCalledWith({ name: 'home' })
})

it('preserves errors returned by the import API', async () => {
  const vm = create()
  axios.post.mockRejectedValue({ response: { data: { errors: ['Unknown vehicle'] } } })
  ImportFuelly.methods.importFuelly.call(vm)
  await flush()
  expect(vm.errors).toEqual(['Unknown vehicle'])
  expect(vm.tryingToCreate).toBe(false)
  expect(vm.$router.push).not.toHaveBeenCalled()
})
