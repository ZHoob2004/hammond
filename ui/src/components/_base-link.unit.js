import { mount, RouterLinkStub } from '@vue/test-utils'
import BaseLink from './_base-link.vue'

const create = (propsData = {}) => mount(BaseLink, {
  propsData, stubs: { RouterLink: RouterLinkStub }, slots: { default: 'Example link' },
})

describe('base link routing and validation', () => {
  let warn
  beforeEach(() => { warn = jest.spyOn(console, 'warn').mockImplementation(() => {}) })
  afterEach(() => warn.mockRestore())

  it.each([
    [{}, 'Invalid <BaseLink> props'],
    [{ href: '/local' }, 'Invalid <BaseLink> href'],
    [{ href: 'http://example.test' }, 'Insecure <BaseLink> href'],
  ])('warns about invalid link configuration %j', (props, message) => {
    const wrapper = create(props)
    expect(warn).toHaveBeenCalledTimes(1)
    expect(warn.mock.calls[0][0]).toContain(message)
    wrapper.destroy()
  })

  it.each([
    [{ href: 'https://example.test/' }, 'https://example.test/'],
    [{ href: 'http://example.test/', allowInsecure: true }, 'http://example.test/'],
  ])('renders external link %j', (props, href) => {
    const wrapper = create(props)
    expect(wrapper.attributes('href')).toBe(href)
    expect(wrapper.attributes('target')).toBe('_blank')
    expect(wrapper.text()).toBe('Example link')
    expect(warn).not.toHaveBeenCalled()
    wrapper.destroy()
  })

  it.each([
    [{ name: 'home' }, { name: 'home', params: {} }],
    [{ name: 'profile', params: { id: '1' } }, { name: 'profile', params: { id: '1' } }],
    [{ to: { name: 'home' } }, { name: 'home', params: {} }],
    [{ to: { name: 'profile', params: { id: '2' } } }, { name: 'profile', params: { id: '2' } }],
  ])('routes internally with %j', (props, expected) => {
    const wrapper = create(props)
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toEqual(expected)
    expect(wrapper.text()).toBe('Example link')
    expect(warn).not.toHaveBeenCalled()
    wrapper.destroy()
  })
})
