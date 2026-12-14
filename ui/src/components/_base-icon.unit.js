import { mount, shallowMount } from '@vue/test-utils'
import BaseIcon from './_base-icon.vue'

it('renders a Font Awesome icon', () => {
  const wrapper = mount(BaseIcon, { propsData: { name: 'sync' } })
  expect(wrapper.find('svg').exists()).toBe(true)
  expect(wrapper.find('svg').classes()).toContain('svg-inline--fa')
  wrapper.destroy()
})

it('renders a custom icon using its CSS module class', () => {
  // Jest does not compile the CSS module; supply the same identity
  // mapping used by vue-jest in the rendered markup.
  const wrapper = shallowMount(BaseIcon, {
    propsData: { source: 'custom', name: 'some-icon' },
    mocks: { $style: { iconCustomSomeIcon: 'iconCustomSomeIcon' } },
  })
  expect(wrapper.classes()).toContain('iconCustomSomeIcon')
  expect(BaseIcon.computed.customIconClass.call({
    name: 'some-icon', $style: { iconCustomSomeIcon: 'hashed-icon-class' },
  })).toBe('hashed-icon-class')
  wrapper.destroy()
})
