<script>
import { latestOdometer, refreshLatestOdometer, changeEntryDistanceUnit } from '@utils/latest-odometer'
import { vehicleDistanceUnit } from '@utils/distance-unit'
import { fuelEconomyDraft, formatFuelEconomy } from '@utils/fuel-economy'
import Layout from '@layouts/main.vue'
import DecimalEntry from '@components/decimalEntry.vue'
import QuickEntryDisplay from '@components/quickEntryDisplay.vue'
import store from '@state/store'

import { mapState } from 'vuex'
import axios from 'axios'
import { round } from 'lodash'
import { format } from 'date-fns'
import { replaceTransactionDay, replaceTransactionTime, transactionTime } from '@utils/transaction-date'

export default {
  page: {
    title: 'Create Fillup',
  },
  components: { Layout, QuickEntryDisplay, DecimalEntry },
  props: {
    vehicle: {
      type: Object,
      required: true,
    },
    fillup: {
      type: Object,
      required: false,
      default: function() {
        return {}
      },
    },
  },
  data() {
    return {
      authError: null,
      tryingToCreate: false,
      showMore: !!(this.fillup.comments || this.fillup.fillingStation),
      quickEntry: null,
      users: [],
      fuelSubTypes: [],
      selectedVehicle: this.vehicle,
      fillupModel: { ...this.fillup },
      processQuickEntry: false,
      odometerSuggestion: null,
      economyPreview: null,
      economyPreviewSerial: 0,
      economyPreviewTimer: null,
      economyPreviewPending: false,
    }
  },

  computed: {
    entryDate: {
      get() {
        const date = this.fillupModel.date
        return date instanceof Date ? new Date(date) : null
      },
      set(day) {
        this.fillupModel.date = replaceTransactionDay(this.fillupModel.date, day)
      },
    },
    entryTime: {
      get() {
        return transactionTime(this.fillupModel.date)
      },
      set(time) {
        this.fillupModel.date = replaceTransactionTime(this.fillupModel.date, time)
      },
    },
    user() {
      return store.state.auth.currentUser
    },
    ...mapState('users', ['me']),
    ...mapState('vehicles', ['fuelUnitMasters', 'fuelTypeMasters', 'vehicles']),
    entryVehicles() {
      const vehicles = this.vehicles || []
      return vehicles.some(vehicle => vehicle.id === this.selectedVehicle.id)
        ? vehicles : [this.selectedVehicle, ...vehicles]
    },
    economyRequest() {
      return fuelEconomyDraft(this.selectedVehicle.id, this.fillupModel, this.fillup.id || '')
    },
    estimatedFuelEconomy() {
      return formatFuelEconomy(this.economyPreview, this.me?.fuelEconomyFormat)
    },
    fuelPriceLabel() {
      const key = this.fuelUnitMasters?.[this.fillupModel.fuelUnit]?.key
      return key ? this.$t('per', { '0': this.$t('price'), '1': this.$t('unit.short.' + key) }) : this.$t('price')
    },
    filteredFuelSubtypes() {
      if (!this.fillupModel.fuelSubType) {
        return this.fuelSubTypes
      }
      return this.fuelSubTypes.filter((option) => {
        return option.toLowerCase().indexOf(this.fillupModel.fuelSubType.toLowerCase()) >= 0
      })
    },
  },
  watch: {
    economyRequest: {
      immediate: true,
      handler(request) {
        this.queueEconomyPreview(request)
      },
    },
    selectedVehicle(vehicle, previous) {
      if (!vehicle || (previous && previous.id === vehicle.id) || this.fillup.id) return
      if (this.me && this.me.id) this.fillupModel.userId = this.me.id
      if (vehicle.fuelUnit != null && this.fillupModel.fuelQuantity == null && this.fillupModel.perUnitPrice == null) {
        this.fillupModel.fuelUnit = vehicle.fuelUnit
      }
      this.fillupModel.distanceUnit = vehicleDistanceUnit(vehicle, this.me)
      this.fillupModel.odoReading = latestOdometer(vehicle, this.fillupModel.distanceUnit)
      this.odometerSuggestion = this.fillupModel.odoReading
      this.fetchVehicleUsers()
      this.fetchVehicleFuelSubTypes()
      this.refreshOdometerDefault()
    },
    quickEntry(entry) {
      this.processQuickEntry = !!entry
    },
  },
  mounted() {
    this.selectedVehicle = this.vehicle
    this.fetchVehicleUsers()
    this.fetchVehicleFuelSubTypes()
    if (!this.fillup.id) {
      this.fillupModel = this.getEmptyFillup()
      this.fillupModel.userId = this.me.id
      this.odometerSuggestion = this.fillupModel.odoReading
      this.refreshOdometerDefault()
    }
  },
  beforeDestroy() {
    clearTimeout(this.economyPreviewTimer)
    this.economyPreviewSerial++
  },
  methods: {
    queueEconomyPreview(request) {
      clearTimeout(this.economyPreviewTimer)
      const serial = ++this.economyPreviewSerial
      this.economyPreview = null
      this.economyPreviewPending = !!request
      if (!request) return
      // Debounce typing, but invalidate an outdated value immediately.
      this.economyPreviewTimer = setTimeout(() => this.fetchEconomyPreview(request, serial), 180)
    },
    async fetchEconomyPreview(request, serial) {
      try {
        const { data } = await axios.post('/api/vehicles/' + request.vehicleId + '/fuel-economy/preview', request.body)
        if (serial === this.economyPreviewSerial) this.economyPreview = data
      } catch (error) {
        if (serial === this.economyPreviewSerial) console.log(error)
      } finally {
        if (serial === this.economyPreviewSerial) this.economyPreviewPending = false
      }
    },
    updateTotal() {
      const { fuelQuantity, perUnitPrice } = this.fillupModel
      this.fillupModel.totalAmount = fuelQuantity == null || perUnitPrice == null
        ? null : round(fuelQuantity * perUnitPrice, 2)
    },
    async finishQuickEntry() {
      if (!this.processQuickEntry || !this.quickEntry) return
      const entry = this.quickEntry
      try {
        await store.dispatch('vehicles/setQuickEntryAsProcessed', { id: entry.id })
        if (this.quickEntry && this.quickEntry.id === entry.id) this.quickEntry = null
      } catch (error) {
        this.$buefy.toast.open({
          message: this.$t('entry.receiptfailed'),
          type: 'is-warning',
          duration: 5000,
        })
      }
    },
    entryError(error) {
      const details = error.response?.data?.errors
      return details ? Object.entries(details).map(([field, message]) => field + ': ' + message).join('; ') : error.message
    },
    changeDistanceUnit(unit) {
      return changeEntryDistanceUnit(this, 'fillupModel', unit, !!this.fillup.id)
    },
    refreshOdometerDefault() {
      return refreshLatestOdometer(this, 'fillupModel', id => axios.get('/api/vehicles/' + id).then(response => response.data))
    },
    formatDate(date) {
      const finalFormat = this.me.dateFormat ? this.me.dateFormat : 'MM/dd/yyyy'
      return format(date, finalFormat)
    },
    selectVehicle(id) {
      const vehicle = this.entryVehicles.find(vehicle => vehicle.id === id)
      if (vehicle && vehicle.id !== this.selectedVehicle.id) this.selectedVehicle = vehicle
    },
    fetchVehicleUsers() {
      const vehicleId = this.selectedVehicle.id
      this.users = []
      store
        .dispatch('vehicles/fetchUsersByVehicleId', { vehicleId })
        .then((data) => {
          if (this.selectedVehicle.id === vehicleId) this.users = data
        })
        .catch((err) => console.log(err))
    },
    fetchVehicleFuelSubTypes() {
      const vehicleId = this.selectedVehicle.id
      this.fuelSubTypes = []
      store
        .dispatch('vehicles/fetchFuelSubtypesByVehicleId', { vehicleId })
        .then((data) => {
          if (this.selectedVehicle.id === vehicleId) this.fuelSubTypes = data
        })
        .catch((err) => console.log(err))
    },
    getEmptyFillup() {
      return {
        vehicleId: this.selectedVehicle.id,
        fuelUnit: this.selectedVehicle.fuelUnit,
        perUnitPrice: null,
        fuelQuantity: null,
        totalAmount: null,
        distanceUnit: vehicleDistanceUnit(this.selectedVehicle, this.me),
        odoReading: latestOdometer(this.selectedVehicle, vehicleDistanceUnit(this.selectedVehicle, this.me)),
        isTankFull: true,
        hasMissedFillup: false,
        date: new Date(),
        fillingStation: '',
        comments: '',
        userId: '',
        fuelSubType: '',
      }
    },
    async createFillup() {
      if (this.tryingToCreate) return
      this.tryingToCreate = true
      this.fillupModel.vehicleId = this.selectedVehicle.id
      //  this.fillupModel.userId = this.me.id
      if (this.fillup.id) {
        axios
          .put(`/api/vehicles/${this.selectedVehicle.id}/fillups/${this.fillup.id}`, this.fillupModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('fillupsavedsuccessfully'),
              type: 'is-success',
              duration: 3000,
            })
            return this.finishQuickEntry()
          })
          .catch((ex) => {
            this.$buefy.toast.open({
              duration: 5000,
              message: this.entryError(ex),
              position: 'is-bottom',
              type: 'is-danger',
            })
          })
          .finally(() => {
            this.tryingToCreate = false
          })
      } else {
        axios
          .post(`/api/vehicles/${this.selectedVehicle.id}/fillups`, this.fillupModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('fillupsavedsuccessfully'),
              type: 'is-success',
              duration: 3000,
            })
            this.fillupModel = this.getEmptyFillup()
            this.fillupModel.userId = this.me.id
            this.odometerSuggestion = this.fillupModel.odoReading
            this.refreshOdometerDefault()
            return this.finishQuickEntry()
          })
          .catch((ex) => {
            this.$buefy.toast.open({
              duration: 5000,
              message: this.entryError(ex),
              position: 'is-bottom',
              type: 'is-danger',
            })
          })
          .finally(() => {
            this.tryingToCreate = false
          })
      }
    },
  },
}
</script>

<template>
  <Layout>
    <div class="columns">
      <div class="column is-two-thirds">
        <h1 class="title">{{ $t(fillup.id ? 'entry.editfillup' : 'createfillup') }}</h1>
        <p class="subtitle">{{ selectedVehicle.nickname }} - {{ selectedVehicle.registration }}</p>
      </div>
      <div class="column is-one-third">
        <QuickEntryDisplay v-model="quickEntry" :user="user" :entry-id="$route.query.quickEntryId || ''" />
      </div>
    </div>
    <form class="transaction-form" @submit.prevent="createFillup">
      <b-field :label="$t('selectvehicle')">
        <b-select :value="selectedVehicle.id" :placeholder="$t('vehicle')" :aria-label="$t('selectvehicle')" required expanded :disabled="!!fillup.id" @input="selectVehicle">
          <option v-for="option in entryVehicles" :key="option.id" :value="option.id">
            {{ option.nickname }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="$t('odometer')" class="entry-addons">
        <p class="control">
          <b-select :value="fillupModel.distanceUnit" @input="changeDistanceUnit" :aria-label="$t('distanceunit')" required>
            <option :value="0">{{ $t('unit.short.miles') }}</option>
            <option :value="1">{{ $t('unit.short.kilometers') }}</option>
          </b-select>
        </p>
        <p class="control is-expanded">
          <input id="fillup-odometer" v-model.number="fillupModel.odoReading" class="input" type="number"
            inputmode="numeric" min="1" max="9007199254740991" step="1" :aria-label="$t('odometer')" required />
        </p>
      </b-field>
      <b-field :label="$t('quantity') + `*`" class="entry-addons" addons>
        <p class="control is-expanded">
          <DecimalEntry id="fillup-quantity" v-model="fillupModel.fuelQuantity" :aria-label="$t('quantity')" positive required @input="updateTotal" />
        </p>
        <b-select v-model.number="fillupModel.fuelUnit" :placeholder="$t('fuelunit')" required>
          <option v-for="(option, key) in fuelUnitMasters" :key="key" :value="Number(key)">
            {{ $t('unit.long.' + option.key) }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="fuelPriceLabel" class="entry-addons"
        ><p class="control">
          <span class="button is-static">{{ me.currency }}</span>
        </p>
        <p class="control is-expanded">
          <DecimalEntry id="fillup-price" v-model="fillupModel.perUnitPrice" :aria-label="fuelPriceLabel" positive required @input="updateTotal" />
        </p>
      </b-field>
      <b-field :label="$t('totalamountpaid')" class="entry-addons">
        <p class="control">
          <span class="button is-static">{{ me.currency }}</span>
        </p>
        <p class="control is-expanded">
          <DecimalEntry id="fillup-total" v-model="fillupModel.totalAmount" :aria-label="$t('totalamountpaid')" positive required />
        </p>
      </b-field>
      <b-field :label="$t('fuelsubtype')">
        <b-autocomplete
          v-model="fillupModel.fuelSubType"
          :data="filteredFuelSubtypes"
          placeholder="Octane etc."
          clearable
          @select="(option) => (fillupModel.fuelSubType = option)"
        >
        </b-autocomplete>
      </b-field>
      <b-field>
        <b-checkbox v-model="fillupModel.isTankFull">{{ $t('getafulltank') }}</b-checkbox>
      </b-field>
      <b-field>
        <b-checkbox v-model="fillupModel.hasMissedFillup">{{ $t('missfillupbefore') }}</b-checkbox>
      </b-field>
      <div v-if="fillupModel.isTankFull && !fillupModel.hasMissedFillup" class="notification is-light py-3 px-3" aria-live="polite" data-testid="fillup-fuel-economy">
        <p class="heading mb-1">{{ $t('economy.estimate') }}</p>
        <p v-if="estimatedFuelEconomy !== '—'" class="title is-5 mb-0" data-testid="fillup-fuel-economy-value">{{ estimatedFuelEconomy }}</p>
        <p v-else class="help">{{ $t(economyPreviewPending ? 'economy.calculating' : 'economy.unavailable') }}</p>
      </div>
      <div class="entry-context">
        <p class="entry-context-title">{{ $t('entry.context') }}</p>
      <b-field :label="$t('expenseby')">
        <b-select v-model="fillupModel.userId" :placeholder="$t('user')" required expanded :disabled="!!fillup.id">
          <option v-for="option in users" :key="option.userId" :value="option.userId">
            {{ option.name }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="$t('fillupdate')">
        <b-datepicker
          v-model="entryDate"
          :date-formatter="formatDate"
          :placeholder="$t('clicktoselect')"
          icon="calendar"
          trap-focus
          :max-date="new Date()"
        >
        </b-datepicker>
      </b-field>
      <b-field :label="$t('time')">
        <input v-model="entryTime" class="input" type="time" step="1" :aria-label="$t('time')" required />
      </b-field>
      </div>
      <b-field>
        <b-switch v-model="showMore">{{ $t('fillmoredetails') }}</b-switch>
      </b-field>
      <fieldset v-if="showMore">
        <b-field :label="$t('fillingstation')">
          <b-input v-model="fillupModel.fillingStation" type="text" expanded></b-input>
        </b-field>
        <b-field :label="$t('comments')">
          <b-input v-model="fillupModel.comments" type="textarea" expanded></b-input>
        </b-field>
      </fieldset>
      <b-field v-if="quickEntry">
        <b-switch v-model="processQuickEntry">{{ $t('markquickentryprocessed') }}</b-switch>
      </b-field>
      <div class="entry-form-actions mt-4">
        <b-button
          tag="button"
          native-type="submit"
          :disabled="tryingToCreate"
          type="is-primary"
          expanded
          :loading="tryingToCreate"
        >{{ $t('save') }}</b-button>
        <router-link class="button" :to="'/vehicles/' + selectedVehicle.id">{{ $t('back') }}</router-link>
      </div>
    </form>
  </Layout>
</template>
