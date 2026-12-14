import Import from './import.vue'
import { mountView } from '../../../tests/unit/helpers'

it('renders the three supported import workflows', () => {
  const wrapper = mountView(Import, { propsData: { user: {} } })
  expect(wrapper.text()).toContain('Fuelly')
  expect(wrapper.text()).toContain('Drivvo')
  expect(wrapper.text()).toMatch(/Generic/i)
  wrapper.destroy()
})
