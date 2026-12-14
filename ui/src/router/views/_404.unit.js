import View404 from './_404.vue'
import { mountView } from '../../../tests/unit/helpers'

it('includes the missing resource in the 404 view', () => {
  const wrapper = mountView(View404, { propsData: { resource: 'Vehicle' } })
  expect(wrapper.text()).toContain('404')
  expect(wrapper.text()).toContain('Vehicle')
  wrapper.destroy()
})
