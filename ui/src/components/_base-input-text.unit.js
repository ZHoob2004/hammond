import { mount, createLocalVue } from '@vue/test-utils'
import Buefy from 'buefy'
import BaseInputText from './_base-input-text.vue'

it('forwards the value and type to Buefy and emits the model update', async () => {
  const localVue = createLocalVue()
  localVue.use(Buefy)
  const wrapper = mount(BaseInputText, {
    localVue, mocks: { $style: {} },
    attrs: { value: 'initial', name: 'example' },
    propsData: { type: 'password' },
  })
  const input = wrapper.find('input')
  expect(input.element.value).toBe('initial')
  expect(input.attributes('type')).toBe('password')
  expect(input.attributes('name')).toBe('example')
  await input.setValue('changed')
  expect(wrapper.emitted('update')).toEqual([['changed']])
  wrapper.destroy()
})

it('allows text-like input types and rejects checkbox', () => {
  expect(BaseInputText.props.type.validator('email')).toBe(true)
  expect(BaseInputText.props.type.validator('password')).toBe(true)
  expect(BaseInputText.props.type.validator('checkbox')).toBe(false)
})
