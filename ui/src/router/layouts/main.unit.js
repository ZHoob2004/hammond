import { shallowMount } from '@vue/test-utils'
import MainLayout from './main.vue'

it('renders navigation and page content', () => {
  const wrapper = shallowMount(MainLayout, { slots: { default: '<p>Hello!</p>' } })
  expect(wrapper.text()).toContain('Hello!')
  expect(wrapper.find('nav-bar-stub').exists()).toBe(true)
  wrapper.destroy()
})
