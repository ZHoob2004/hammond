import { shallowMount } from '@vue/test-utils'
import MainLayout from './main.vue'

it('renders navigation and page content', () => {
  const wrapper = shallowMount(MainLayout, { slots: { default: '<p>Hello!</p>' }, stubs: { NavBar: { render(h) { return h('nav', { attrs: { 'data-test': 'navigation' } }) } } } })
  expect(wrapper.text()).toContain('Hello!')
  expect(wrapper.find('[data-test="navigation"]').exists()).toBe(true)
  wrapper.destroy()
})
