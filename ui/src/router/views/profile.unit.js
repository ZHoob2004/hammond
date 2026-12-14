import Profile from './profile.vue'
import { mountView } from '../../../tests/unit/helpers'

it('renders the supplied profile name and metadata', () => {
  const user = { name: 'Example driver' }
  const wrapper = mountView(Profile, { propsData: { user } })
  expect(wrapper.text()).toContain(user.name)
  expect(Profile.page.call({ user }).title).toBe(user.name)
  wrapper.destroy()
})
