import NavBar from './nav-bar.vue'
import { mountView } from '../../tests/unit/helpers'

describe('navigation state', () => {
  it.each([[null, false], [{ role: 'USER' }, false], [{ role: 'ADMIN' }, true]])('reflects session %j', (currentUser, isAdmin) => {
    const wrapper = mountView(NavBar, {
      modules: {
        auth: { state: { currentUser }, getters: { loggedIn: state => !!state.currentUser } },
        vehicles: { getters: { unprocessedQuickEntries: () => [{ id: 'receipt' }] } },
      },
    })
    expect(wrapper.vm.loggedIn).toBe(!!currentUser)
    expect(wrapper.vm.isAdmin).toBe(isAdmin)
    expect(wrapper.vm.loggedInNavRoutes.map(r => r.name)).toContain('settings')
    expect(wrapper.vm.loggedOutNavRoutes.map(r => r.name)).toEqual(['login'])
    expect(wrapper.vm.loggedInNavRoutes.find(r => r.name === 'quickEntries').badge()).toBe(1)
    wrapper.destroy()
  })
})
