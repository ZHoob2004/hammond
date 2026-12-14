import { mount, createLocalVue } from '@vue/test-utils'
import NavBarRoutes from './nav-bar-routes.vue'

it('renders static and dynamic titles and only positive badges', () => {
  const localVue = createLocalVue()
  localVue.component('BaseLink', { props: ['to'], render(h) { return h('span', { class: 'test-link' }, this.$slots.default) } })
  localVue.component('b-tag', { render(h) { return h('span', { class: 'test-badge' }, this.$slots.default) } })
  const routes = [
    { name: 'home', title: 'Home' },
    { name: 'quick', title: () => 'Quick entries', badge: () => 3 },
    { name: 'other', title: 'Other', badge: 0 },
  ]
  const wrapper = mount({ render(h) { return h('div', [h(NavBarRoutes, { props: { routes } })]) } }, { localVue })
  expect(wrapper.findAll('.test-link')).toHaveLength(3)
  expect(wrapper.text()).toContain('Home')
  expect(wrapper.text()).toContain('Quick entries')
  expect(wrapper.findAll('.test-badge')).toHaveLength(1)
  expect(wrapper.find('.test-badge').text()).toBe('3')
  wrapper.destroy()
})
