import { mount, shallowMount } from '@vue/test-utils'
import BaseIcon from './_base-icon.vue'

it('renders a Font Awesome icon', () => {
  const wrapper = mount(BaseIcon, { propsData: { name: 'sync' } })
  expect(wrapper.find('svg').exists()).toBe(true)
  expect(wrapper.find('svg').classes()).toContain('svg-inline--fa')
  wrapper.destroy()
})

it('renders a custom icon using its CSS module class', () => {
  const wrapper = shallowMount(BaseIcon, {
    propsData: { source: 'custom', name: 'some-icon' },
  })
  expect(wrapper.classes()).toContain('iconCustomSomeIcon')
  expect(wrapper.vm.customIconClass).toBe('iconCustomSomeIcon')
  wrapper.destroy()
})
