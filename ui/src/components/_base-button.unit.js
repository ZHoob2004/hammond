import { mount, createLocalVue } from '@vue/test-utils'
import Buefy from 'buefy'
import BaseButton from './_base-button.vue'

it('renders slot content and forwards clicks to its listener', async () => {
  const localVue = createLocalVue()
  localVue.use(Buefy)
  const click = jest.fn()
  const wrapper = mount(BaseButton, {
    localVue, mocks: { $style: { button: 'test-button' } },
    slots: { default: '<span>Save vehicle</span>' }, listeners: { click },
  })
  expect(wrapper.text()).toContain('Save vehicle')
  expect(wrapper.find('button').exists()).toBe(true)
  await wrapper.find('button').trigger('click')
  expect(click).toHaveBeenCalledTimes(1)
  wrapper.destroy()
})
