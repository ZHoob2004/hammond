import axios from 'axios'

export const state = {
  currentUser: null,
  initialized: null,
  revision: 0,
}

export const mutations = {
  SET_CURRENT_USER(state, newValue) {
    // Never persist a credential or trust a cached local-storage identity.
    // The server response contains only profile metadata and a cache ID.
    state.currentUser = newValue ? {
      name: newValue.name, email: newValue.email, role: newValue.role, sessionId: newValue.sessionId,
    } : null
    if (newValue?.authMethod === 'proxy' && typeof newValue.sessionId === 'string' && newValue.sessionId.startsWith('proxy_')) {
      state.currentUser.authMethod = 'proxy'
      state.currentUser.logoutUrl = newValue.logoutUrl || ''
      // Not an authentication credential. The server independently
      // validates the trusted proxy assertion on every request.
      axios.defaults.headers.common['X-Hammond-Session'] = newValue.sessionId
    } else {
      delete axios.defaults.headers.common['X-Hammond-Session']
    }
    state.revision = (state.revision || 0) + 1
  },
  SET_INITIALIZATION_STATUS(state, newValue) {
    state.initialized = newValue
  },
}

export const getters = {
  loggedIn(state) {
    return !!state.currentUser
  },
  isInitialized(state) {
    return state.initialized == null || state.initialized.initialized
  },
}

function clearAccountCaches(commit) {
  commit('users/CACHE_MY_USER', null, { root: true })
  commit('vehicles/CLEAR_ACCOUNT_CACHE', null, { root: true })
  commit('utils/CACHE_SETTINGS', null, { root: true })
}

async function loadAccountResources(dispatch) {
  if (!dispatch) return
  const requests = [
    ['vehicles/fetchMasters', null],
    ['vehicles/fetchVehicles', null],
    ['vehicles/fetchQuickEntries', { force: true }],
    ['users/me', null],
    ['utils/getSettings', null],
  ]
  await Promise.all(requests.map(([name, payload]) =>
    Promise.resolve(dispatch(name, payload, { root: true })).catch(() => null)))
}

export const actions = {
  init() {
    // Remove obsolete bearer credentials from installations upgraded
    // from earlier versions. Browser requests authenticate with cookies.
    try {
      window.localStorage.removeItem('auth.currentUser')
      window.localStorage.removeItem('system.initialized')
    } catch (_) {}
    delete axios.defaults.headers.common.Authorization
    delete axios.defaults.headers.common['X-Hammond-Session']
    axios.defaults.headers.common['X-Hammond-CSRF'] = '1'
  },

  async logIn({ commit, dispatch, getters }, { username, password } = {}) {
    if (getters.loggedIn) return dispatch('validate')
    const { data } = await axios.post('/api/auth/browser/login', { email: username, password })
    clearAccountCaches(commit)
    commit('SET_CURRENT_USER', data)
    await loadAccountResources(dispatch)
    return data
  },

  async logOut({ commit }) {
    commit('SET_CURRENT_USER', null)
    clearAccountCaches(commit)
    // Unlike JS-stored credentials, HttpOnly cookies cannot be cleared
    // locally. Require the server's logout response; do not report a
    // successful logout while offline.
    const response = await axios.post('/api/auth/browser/logout', {})
    return response?.data
  },

  async validate({ commit, state, dispatch }) {
    const revision = state.revision
    try {
      const { data } = await axios.post('/api/auth/browser/session', {})
      if (state.revision !== revision) return state.currentUser
      const changed = state.currentUser?.sessionId !== data.sessionId
      if (changed) clearAccountCaches(commit)
      commit('SET_CURRENT_USER', data)
      if (changed) await loadAccountResources(dispatch)
      return state.currentUser || data
    } catch (_) {
      if (state.revision !== revision) return state.currentUser
      commit('SET_CURRENT_USER', null)
      clearAccountCaches(commit)
      return null
    }
  },

  systemInitialized({ commit }) {
    return axios.get('/api/system/status').then(({ data }) => {
      commit('SET_INITIALIZATION_STATUS', data)
      return data
    })
  },
}
