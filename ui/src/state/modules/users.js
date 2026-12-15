import axios from 'axios'

export const state = {
  cached: [],
  me: null,
}

export const getters = {}

export const mutations = {
  CACHE_USER(state, newUser) {
    state.cached.push(newUser)
  },
  CACHE_MY_USER(state, newUser) {
    state.me = newUser
    if (!newUser) state.cached = []
  },
}

export const actions = {
  init({ dispatch, rootState }) {
    const { currentUser } = rootState.auth
    if (currentUser != null) {
      dispatch('me')
    }
  },
  forceMe(context) {
    return loadMyAccount(context)
  },
  users() {
    return axios
      .get('/api/users')
      .then((response) => {
        return response.data
      })
      .catch((error) => {
        if (error.response && error.response.status === 401) {
        } else {
          console.warn(error)
        }
        return null
      })
  },
  me(context) {
    const { state, rootState } = context
    const email = rootState?.auth?.currentUser?.email
    if (state.me && (!rootState || state.me.email === email)) {
      return Promise.resolve(state.me)
    }
    return loadMyAccount(context)
  },
  fetchUser({ commit, state, rootState }, { username }) {
    // 1. Check if we already have the user as a current user.
    const { currentUser } = rootState.auth
    if (currentUser && currentUser.username === username) {
      return Promise.resolve(currentUser)
    }

    // 2. Check if we've already fetched and cached the user.
    const matchedUser = state.cached.find((user) => user.username === username)
    if (matchedUser) {
      return Promise.resolve(matchedUser)
    }
  },
}


// Ignore a response belonging to an account that has since signed out or
// switched. The email is stable across token refreshes.
function loadMyAccount({ commit, rootState }) {
  const email = rootState?.auth?.currentUser?.email
  const session = rootState?.auth?.currentUser?.refreshToken
  const sameAccount = () => !rootState || (rootState.auth?.currentUser?.email === email &&
    rootState.auth?.currentUser?.refreshToken === session)
  if (rootState && !email) return Promise.resolve(null)
  return axios.get('/api/me').then(response => {
    if (!sameAccount()) return null
    commit('CACHE_MY_USER', response.data)
    return response.data
  }).catch(error => {
    if (!sameAccount()) return null
    if (error.response && error.response.status === 401) {
      commit('CACHE_MY_USER', null)
    } else {
      console.warn(error)
    }
    return null
  })
}
