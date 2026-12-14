import { mount, createLocalVue } from '@vue/test-utils'
import NavBarRoutes from './nav-bar-routes.vue'

it('renders static and dynamic titles and only positive badges', () => {
  const localVue = createLocalVue()
  localVue.component('BaseLink', { props: ['to'], template: '<span class="test-link"><slot /></span>' })
  localVue.component('b-tag', { template: '<span class="test-badge"><slot /></span>' })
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
