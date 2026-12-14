import { createLocalVue, shallowMount, RouterLinkStub } from '@vue/test-utils'
import Vuex from 'vuex'
import Buefy from 'buefy'
import messages from '../../src/locales/en.json'
import get from 'lodash/get'

export const flush = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

export function mountView(component, { modules = {}, mocks = {}, stubs = {}, ...options } = {}) {
  const localVue = createLocalVue()
  localVue.use(Vuex)
  localVue.use(Buefy)
  const store = new Vuex.Store({
    modules: Object.fromEntries(Object.entries(modules).map(([key, value]) => [key, { namespaced: true, ...value }])),
  })
  const translate = (key, params = {}) => String(get(messages, key, key)).replace(/\{(\w+)\}/g, (_, name) => params[name] ?? '')
  return shallowMount(component, {
    localVue, store,
    mocks: { $t: translate, $tc: translate, $style: {}, ...mocks },
    stubs: { Layout: { template: '<main><slot /></main>' }, RouterLink: RouterLinkStub, BaseIcon: true, ...stubs },
    ...options,
  })
}
