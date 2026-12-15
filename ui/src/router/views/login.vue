<script>
import Layout from '@layouts/main.vue'
import { authMethods } from '@state/helpers'
import appConfig from '@src/app.config'
import store from '@state/store'
import axios from 'axios'
import { safeReturnPath } from '@utils/auth-return'

export default {
  page: {
    title: 'Log in',
    meta: [{ name: 'description', content: `Log in to ${appConfig.title}` }],
  },
  components: { Layout },
  data() {
    return {
      username: '',
      password: '',
      authError: null,
      tryingToLogIn: false,
      errorMessage: '',
      oidc: null,
      oidcPending: false,
      proxy: null,
    }
  },
  computed: {
    placeholders() {
      return process.env.NODE_ENV === 'production'
        ? {}
        : {
            username: this.$t('enterusername'),
            password: this.$t('enterpassword'),
          }
    },
  },
  async mounted() {
    const [oidc, proxy] = await Promise.all([
      axios.get('/api/auth/oidc/config').catch(() => null),
      axios.get('/api/auth/proxy/config').catch(() => null),
    ])
    this.oidc = oidc?.data
    this.proxy = proxy?.data
  },
  methods: {
    ...authMethods,
    async startOIDC() {
      this.oidcPending = true
      this.errorMessage = ''
      this.authError = null
      try {
        const { data } = await axios.post('/api/auth/oidc/start', {
          returnTo: safeReturnPath(this.$route.query.redirectFrom),
        })
        window.location.assign(data.url)
      } catch (error) {
        this.authError = error
        this.errorMessage = this.$t('oidc.unavailable')
        this.oidcPending = false
      }
    },
    // Try to log the user in with the username
    // and password they provided.
    tryToLogIn() {
      this.tryingToLogIn = true
      this.errorMessage = ''
      // Reset the authError if it existed.
      this.authError = null
      return this.logIn({
        username: this.username,
        password: this.password,
      })
        .then((token) => {
          this.tryingToLogIn = false
          store.dispatch('users/me').then((data) => {
            this.$router.push(this.$route.query.redirectFrom ? safeReturnPath(this.$route.query.redirectFrom) : { name: 'home' })
          })
          // Redirect to the originally requested page, or to the home page
        })
        .catch((error) => {
          if (error.response?.data?.errors?.login) {
            this.errorMessage = error.response.data.errors.login
          } else if (this.proxy?.asserted) {
            this.errorMessage = this.$t('proxy.linkFailed')
          }
          this.tryingToLogIn = false
          this.authError = error
        })
    },
  },
}
</script>

<template>
  <Layout>
    <b-notification v-if="$route.query.oidcError" type="is-danger" :closable="false" role="alert">
      {{ $t('oidc.failed') }}
    </b-notification>
    <b-notification v-if="$route.query.logoutError" type="is-danger" :closable="false" role="alert">
      {{ $t('oidc.logoutFailed') }}
      <router-link :to="{ name: 'logout' }">{{ $t('oidc.retryLogout') }}</router-link>
    </b-notification>
    <b-notification v-if="$route.query.proxyLogout" type="is-info" :closable="false">
      {{ $t('proxy.logoutNotice') }}
      <router-link :to="{ name: 'home' }">{{ $t('menu.home') }}</router-link>
    </b-notification>
    <b-notification v-else-if="proxy && proxy.asserted" type="is-info" :closable="false">
      {{ $t('proxy.linkDescription') }}
    </b-notification>
    <div v-if="oidc && oidc.enabled && !(proxy && proxy.asserted)" class="box">
      <b-button type="is-primary" expanded :loading="oidcPending" :disabled="tryingToLogIn" @click="startOIDC">
        {{ $t('oidc.signIn', { provider: oidc.label }) }}
      </b-button>
      <p class="help">{{ $t('oidc.localFallback') }}</p>
    </div>
    <form v-if="!($route.query.proxyLogout && proxy && proxy.asserted)" @submit.prevent="tryToLogIn">
      <b-field :label="$t('email')"> <b-input v-model="username" tag="b-input" name="username" type="email" :placeholder="placeholders.username"/></b-field>
      <b-field :label="$t('password')">
        <b-input v-model="password" tag="b-input" name="password" type="password" :placeholder="placeholders.password" />
      </b-field>
      <b-button tag="button" native-type="submit" :disabled="tryingToLogIn" type="is-primary">
        <BaseIcon v-if="tryingToLogIn" name="sync" spin />
        <span v-else>
          {{ proxy && proxy.asserted ? $t('proxy.link') : $t('login') }}
        </span>
      </b-button>
      <p v-if="authError"> {{ $t('loginerror', { msg: errorMessage }) }}</p>
    </form>
  </Layout>
</template>
