import dispatchAll from './dispatch-action-for-all-modules'
import store from '@state/store'

jest.mock('@state/modules', () => ({ __esModule: true, default: {} }))
jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn() } }))

beforeEach(() => store.dispatch.mockClear())

it('dispatches each namespaced action including deeply nested modules', () => {
  const action = jest.fn()
  dispatchAll('init', { modules: {
    a: { namespaced: true, actions: { init: action }, modules: {
      b: { namespaced: true, modules: {
        c: { namespaced: true, actions: { init: action } },
      } },
    } },
    other: { namespaced: true, actions: { different: action } },
  } })
  expect(store.dispatch.mock.calls).toEqual([['a/init'], ['a/b/c/init']])
})

it('dispatches global actions once even when multiple modules define them', () => {
  const action = jest.fn()
  dispatchAll('init', { modules: {
    a: { actions: { init: action } },
    b: { modules: { c: { actions: { init: action } } } },
    d: { namespaced: true, actions: { init: action } },
  } })
  expect(store.dispatch.mock.calls).toEqual([['d/init'], ['init']])
})
