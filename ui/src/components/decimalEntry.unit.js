import { mount } from '@vue/test-utils'
import DecimalEntry from './decimalEntry.vue'

const make = (propsData = {}, attrs = {}) => mount(DecimalEntry, {
  propsData, attrs, mocks: { $t: key => key },
})

it('renders the native decimal keyboard hint and passes through labels and required', async () => {
  const wrapper = make({ value: 1.23456 }, { id: 'price', required: true, 'aria-label': 'Price' })
  const input = wrapper.find('input')
  expect(input.attributes('inputmode')).toBe('decimal')
  expect(input.attributes('type')).toBe('text')
  expect(input.attributes('id')).toBe('price')
  expect(input.attributes('aria-label')).toBe('Price')
  expect(input.element.required).toBe(true)
  expect(input.element.value).toBe('1.23456')
  await input.setValue('2,500')
  expect(wrapper.emitted('input').pop()).toEqual([2.5])
  await wrapper.setProps({ value: 2.5 })
  expect(input.element.value).toBe('2,500')
  await input.setValue('2,')
  await wrapper.setProps({ value: 2 })
  expect(input.element.value).toBe('2,')
  await wrapper.setProps({ value: null })
  expect(input.element.value).toBe('')
  expect(input.element.checkValidity()).toBe(false)
  wrapper.destroy()
})

it('does not coerce malformed input and accepts zero only when allowed', async () => {
  const wrapper = make({ value: 5, positive: true })
  const input = wrapper.find('input')
  await input.setValue('5xyz')
  expect(wrapper.emitted('input').pop()).toEqual([null])
  expect(input.element.checkValidity()).toBe(false)
  await wrapper.setProps({ value: null })
  expect(input.element.value).toBe('5xyz')
  await input.setValue('0')
  expect(input.element.checkValidity()).toBe(false)
  await wrapper.setProps({ positive: false })
  expect(input.element.checkValidity()).toBe(true)
  expect(wrapper.emitted('input').pop()).toEqual([0])
  wrapper.destroy()
})
