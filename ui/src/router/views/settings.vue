<script>
import Layout from '@layouts/main.vue'
import { mapState } from 'vuex'
import store from '@state/store'
import axios from 'axios'
import { FUEL_ECONOMY_OPTIONS, fuelEconomyFormat } from '@utils/fuel-economy'

export default {
  page: {
    title: 'Settings',
  },
  components: { Layout },
  props: {
    user: {
      type: Object,
      required: true,
    },
    me: {
      type: Object,
      required: true,
    },
  },
  data: function() {
    return {
      settingsModel: {
        currency: this.me.currency,
        distanceUnit: this.me.distanceUnit,
        dateFormat: this.me.dateFormat,
        fuelEconomyFormat: fuelEconomyFormat(this.me.fuelEconomyFormat),
      },
      tryingToSave: false,
      oidc: null,
      linkPassword: '',
      linking: false,
      linkError: '',
      fuelEconomyOptions: FUEL_ECONOMY_OPTIONS,
      changePassModel: {
        old: '',
        new: '',
        renew: '',
      },
      dateFormatMasters: ['dd/MM/yyyy', 'MM/dd/yyyy', 'yyyy/MM/dd'],
    }
  },
  computed: {
    ...mapState('vehicles', ['currencyMasters', 'distanceUnitMasters']),
    passwordValid() {
      if (this.changePassModel.new === '' || this.changePassModel.renew === '') {
        return true
      }

      return this.changePassModel.new === this.changePassModel.renew
    },
    filteredCurrencyMasters() {
      return this.currencyMasters.filter((option) => {
        return (
          option.namePlural
            .toString()
            .toLowerCase()
            .indexOf(this.settingsModel.currency.toLowerCase()) >= 0 ||
          option.code
            .toString()
            .toLowerCase()
            .indexOf(this.settingsModel.currency.toLowerCase()) >= 0
        )
      })
    },
  },
  watch: {
    'me.fuelEconomyFormat'(value, previous) {
      // Do not overwrite an unsaved choice when the account loads.
      if (this.settingsModel.fuelEconomyFormat === fuelEconomyFormat(previous)) {
        this.settingsModel.fuelEconomyFormat = fuelEconomyFormat(value)
      }
    },
  },
  async mounted() {
    try {
      const { data } = await axios.get('/api/auth/oidc/link')
      this.oidc = data
    } catch (_) {}
  },
  methods: {
    async linkOIDC() {
      this.linking = true
      this.linkError = ''
      try {
        const { data } = await axios.post('/api/auth/oidc/link/start', { password: this.linkPassword })
        this.linkPassword = ''
        window.location.assign(data.url)
      } catch (_) {
        this.linkPassword = ''
        this.linkError = this.$t('oidc.linkFailed')
        this.linking = false
      }
    },
    changePassword() {
      if (!this.passwordValid) {
        return
      }
      this.tryingToSavePass = true

      axios
        .post('/api/changePassword', {
          oldPassword: this.changePassModel.old,
          newPassword: this.changePassModel.new,
        })
        .then((data) => {
          this.$buefy.toast.open({
            message: this.user.authMethod === 'proxy'
              ? this.$t('proxy.passwordChanged') : 'Password changed successfully. You will be logged out now.',
            type: 'is-success',
            duration: 3000,
          })
          if (this.user.authMethod === 'proxy') {
            this.changePassModel = { old: '', new: '', renew: '' }
            return
          }
          this.$router
            .push({ name: 'logout' })
            .then((succ) => {
              console.log(succ)
            })
            .catch((err) => console.log('error:', err))
        })
        .catch((ex) => {
          let errorMessage = ex.message
          if (ex.response && ex.response.data?.errors?.changePassword) {
            errorMessage = ex.response.data?.errors?.changePassword
          }
          this.$buefy.toast.open({
            duration: 5000,
            message: errorMessage,
            position: 'is-bottom',
            type: 'is-danger',
          })
        })
        .finally(() => {
          this.tryingToSavePass = false
        })
    },
    saveSettings() {
      this.tryingToSave = true
      store
        .dispatch(`utils/saveUserSettings`, { settings: this.settingsModel })
        .then((data) => {
          this.$buefy.toast.open({
            message: this.$t('settingssaved'),
            type: 'is-success',
            duration: 3000,
          })
        })
        .catch((ex) => {
          this.$buefy.toast.open({
            duration: 5000,
            message: ex,
            position: 'is-bottom',
            type: 'is-danger',
          })
        })
        .finally(() => {
          this.tryingToSave = false
        })
    },
    formatCurrency(option) {
      return `${option.namePlural} (${option.code})`
    },
  },
}
</script>

<template>
  <Layout>
    <h1 class="title">{{ $t('yoursettings') }}</h1>
    <div class="columns"
      ><div class="column">
        <form class="box " @submit.prevent="saveSettings">
          <h1 class="subtitle">
            {{ $t('settingdesc') }}
          </h1>
          <b-field :label="$t('currency')">
            <b-autocomplete
              v-model="settingsModel.currency"
              :custom-formatter="formatCurrency"
              :placeholder="$t('currency')"
              :data="filteredCurrencyMasters"
              :keep-first="true"
              :open-on-focus="true"
              required
              @select="(option) => (selected = option)"
            ></b-autocomplete>
          </b-field>
          <b-field :label="$t('distanceunit')">
            <b-select v-model.number="settingsModel.distanceUnit" placeholder="Distance Unit" required expanded>
              <option v-for="(option, key) in distanceUnitMasters" :key="key" :value="key">
                {{ `${$t('unit.long.' + option.key)} (${$t('unit.short.' + option.key)})` }}
              </option>
            </b-select>
          </b-field>
          <b-field :label="$t('defaultfueleconomy')">
            <b-select v-model="settingsModel.fuelEconomyFormat" required expanded>
              <option v-for="option in fuelEconomyOptions" :key="option.value" :value="option.value">
                {{ option.label }}
              </option>
            </b-select>
          </b-field>
          <b-field :label="$t('dateformat')">
            <b-select v-model.number="settingsModel.dateFormat" placeholder="Date Format" required expanded>
              <option v-for="option in dateFormatMasters" :key="option" :value="option">
                {{ `${option}` }}
              </option>
            </b-select>
          </b-field>
          <br />
          <b-field>
            <b-button tag="button" native-type="submit" :disabled="tryingToSave" type="is-primary" expanded> {{ $t('save') }} </b-button>
          </b-field>
        </form>
      </div>
      <div class="column">
        <div v-if="user.authMethod === 'proxy'" class="box">
          <h1 class="subtitle">{{ $t('proxy.account') }}</h1>
          <p>{{ $t('proxy.managed') }}</p>
        </div>
        <div v-if="oidc && oidc.enabled" class="box">
          <h1 class="subtitle">{{ $t('oidc.account', { provider: oidc.label }) }}</h1>
          <p v-if="$route.query.oidcError" class="help is-danger" role="alert">{{ $t('oidc.linkFailed') }}</p>
          <p v-if="oidc.linked" class="has-text-success">{{ $t('oidc.linked') }}</p>
          <p v-else-if="user.authMethod === 'proxy'">{{ $t('proxy.oidcLinkRoute') }}</p>
          <form v-else-if="oidc.canLink" @submit.prevent="linkOIDC">
            <p class="mb-3">{{ $t('oidc.linkDescription') }}</p>
            <b-field :label="$t('oidc.currentPassword')">
              <b-input v-model="linkPassword" type="password" required autocomplete="current-password" />
            </b-field>
            <b-button type="is-primary" native-type="submit" :loading="linking" :disabled="!linkPassword" expanded>{{ $t('oidc.link') }}</b-button>
            <p v-if="linkError" class="help is-danger" role="alert">{{ linkError }}</p>
          </form>
        </div>
        <form v-if="!oidc || !oidc.enabled || oidc.canLink" class="box" @submit.prevent="changePassword">
          <h1 class="subtitle">{{ $t('changepassword') }}</h1>
          <b-field :label="$t('oldpassword')">
            <b-input v-model="changePassModel.old" required minlength="6" password-reveal type="password"></b-input>
          </b-field>
          <b-field :label="$t('newpassword')">
            <b-input v-model="changePassModel.new" required minlength="6" password-reveal type="password"></b-input>
          </b-field>
          <b-field :label="$t('repeatnewpassword')">
            <b-input v-model="changePassModel.renew" required minlength="6" password-reveal type="password"></b-input>
          </b-field>
          <p v-if="!passwordValid" class="help is-danger">{{ $t('passworddontmatch') }}</p>
          <b-field>
            <b-button tag="button" native-type="submit" :disabled="!passwordValid" type="is-primary" expanded>
              {{ $t('changepassword') }}
            </b-button>
          </b-field>
        </form>
      </div>
    </div>
    <hr />
    <div class="columns">
      <div class="twelve">
        <h3 class="title">{{ $t('moreinfo') }}</h3>
        <table class="table is-hoverable">
          <tr>
            <td>{{ $t('currentversion') }}</td>
            <td>2022.07.06</td>
          </tr>
          <tr>
            <td>Website</td>
            <td><a href="https://github.com/alfhou/hammond" target="_blank">https://github.com/alfhou/hammond</a></td>
          </tr>
          <tr>
            <td>{{ $t('foundabug') }}</td>
            <td
              ><a href="https://github.com/alfhou/hammond/issues?q=is%3Aissue+is%3Aopen+sort%3Aupdated-desc" target="_blank" rel="noopener noreferrer"
                >Report here</a
              ></td
            >
          </tr>
          <tr>
            <td>{{ $t('featurerequest') }}</td>
            <td
              ><a href="https://github.com/alfhou/hammond/issues?q=is%3Aissue+is%3Aopen+sort%3Aupdated-desc" target="_blank" rel="noopener noreferrer"
                >Request here</a
              ></td
            >
          </tr>
        </table>
      </div>
    </div>
  </Layout>
</template>
