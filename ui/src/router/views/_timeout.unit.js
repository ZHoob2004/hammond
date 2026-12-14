import axios from 'axios'
import Timeout from './_timeout.vue'
import { mountView, flush } from '../../../tests/unit/helpers'

jest.mock('axios', () => ({ head: jest.fn() }))

it('displays the offline view after a failed connectivity check', async () => {
  axios.head.mockRejectedValue(new Error('offline'))
  const wrapper = mountView(Timeout)
  await flush()
  await wrapper.vm.$nextTick()
  expect(axios.head).toHaveBeenCalledWith('/api/ping')
  expect(wrapper.vm.offlineConfirmed).toBe(true)
  wrapper.destroy()
})
