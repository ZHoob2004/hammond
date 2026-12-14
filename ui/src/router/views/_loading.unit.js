import Loading from './_loading.vue'
import { mountView } from '../../../tests/unit/helpers'

it('renders a loading indicator', () => {
  const wrapper = mountView(Loading)
  expect(wrapper.find('base-icon-stub').exists()).toBe(true)
  wrapper.destroy()
})
