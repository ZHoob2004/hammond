import Loading from './_loading.vue'
import { mountView } from '../../../tests/unit/helpers'

it('renders a loading indicator', () => {
  const wrapper = mountView(Loading, { stubs: { BaseIcon: { props: ['name', 'spin'], render(h) { return h('span', { attrs: { 'data-icon': this.name } }) } } } })
  expect(wrapper.find('[data-icon="sync"]').exists()).toBe(true)
  wrapper.destroy()
})
