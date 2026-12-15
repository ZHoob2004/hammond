import axios from 'axios'

export const state = {
  currentUser: getSavedState('auth.currentUser'),
  initialized: getSavedState('system.initialized'),
}

export const mutations = {
  SET_CURRENT_USER(state, newValue) {
    state.currentUser = newValue
    saveState('auth.currentUser', newValue)
    setDefaultAuthHeaders(state)
  },
  SET_INITIALIZATION_STATUS(state, newValue) {
    state.initialized = newValue
    saveState('system.initialized', newValue)
  },
}

export const getters = {
  // Whether the user is currently logged in.
  loggedIn(state) {
    return !!state.currentUser
  },
  isInitialized(state) {
    return state.initialized == null || state.initialized.initialized
  },
}

export const actions = {
  // This is automatically run in `src/state/store.js` when the app
  // starts, along with any other actions named `init` in other modules.
  init({ state, dispatch }) {
    dispatch('systemInitialized')
    setDefaultAuthHeaders(state)
    dispatch('validate')
  },

  logIn({ commit, dispatch, getters }, { username, password } = {}) {
    if (getters.loggedIn) return dispatch('validate')

    return axios.post('/api/login', { email: username, password }).then((response) => {
      const user = response.data
      // Preferences are account-specific; never carry the previous account's cache into login.
      clearAccountCaches(commit)
      commit('SET_CURRENT_USER', user)
      dispatch('vehicles/fetchMasters', null, { root: true })
      dispatch('vehicles/fetchQuickEntries', { force: true }, { root: true })
      return user
    })
  },

  // Clear the browser immediately and revoke the server-side session.
  logOut({ commit, state }) {
    const refreshToken = state?.currentUser?.refreshToken
    commit('SET_CURRENT_USER', null)
    clearAccountCaches(commit)
    if (!refreshToken) return Promise.resolve()
    return axios.post('/api/logout', { refreshToken }).catch(() => {
      // Local logout must still work if the server is unreachable.
    })
  },

  // Validates the current user's token and refreshes it
  // with new data from the API.
  validate({ commit, state }) {
    if (!state.currentUser) return Promise.resolve(null)

    const refreshToken = state.currentUser.refreshToken
    const sameSession = () => state.currentUser?.refreshToken === refreshToken
    return axios
      .post('/api/refresh', { refreshToken })
      .then((response) => {
        if (!sameSession()) return null
        const user = response.data
        commit('SET_CURRENT_USER', user)
        return user
      })
      .catch(() => {
        if (!sameSession()) return null
        commit('SET_CURRENT_USER', null)
        clearAccountCaches(commit)
        return null
      })
  },

  systemInitialized({ commit, state }) {
    return axios.get('/api/system/status').then((response) => {
      const data = response.data
      commit('SET_INITIALIZATION_STATUS', data)
      return data
    })
  },
}

// ===
// Private helpers
// ===

function clearAccountCaches(commit) {
  commit('users/CACHE_MY_USER', null, { root: true })
  commit('vehicles/CLEAR_ACCOUNT_CACHE', null, { root: true })
}

function getSavedState(key) {
  try {
    return JSON.parse(window.localStorage.getItem(key))
  } catch (_) {
    return null
  }
}

function saveState(key, state) {
  window.localStorage.setItem(key, JSON.stringify(state))
}

function setDefaultAuthHeaders(state) {
  axios.defaults.headers.common.Authorization = state.currentUser ? state.currentUser.token : ''
}
