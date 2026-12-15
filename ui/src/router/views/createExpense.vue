<script>
import { latestOdometer, refreshLatestOdometer, changeEntryDistanceUnit } from '@utils/latest-odometer'
import { vehicleDistanceUnit } from '@utils/distance-unit'
import Layout from '@layouts/main.vue'
import DecimalEntry from '@components/decimalEntry.vue'
import QuickEntryDisplay from '@components/quickEntryDisplay.vue'
import { mapState } from 'vuex'
import axios from 'axios'
import store from '@state/store'
import { format } from 'date-fns'
import { replaceTransactionDay, replaceTransactionTime, transactionTime } from '@utils/transaction-date'

export default {
  page: {
    title: 'Create Expense',
  },
  components: { Layout, QuickEntryDisplay, DecimalEntry },
  props: {
    vehicle: {
      type: Object,
      required: true,
    },
    expense: {
      type: Object,
      required: false,
      default: function() {
        return {}
      },
    },
  },
  data() {
    return {
      tryingToCreate: false,
      showMore: !!(this.expense.comments),
      quickEntry: null,
      users: [],
      selectedVehicle: this.vehicle,
      expenseModel: { ...this.expense },
      processQuickEntry: false,
      odometerSuggestion: null,
    }
  },

  computed: {
    entryDate: {
      get() {
        const date = this.expenseModel.date
        return date instanceof Date ? new Date(date) : null
      },
      set(day) {
        this.expenseModel.date = replaceTransactionDay(this.expenseModel.date, day)
      },
    },
    entryTime: {
      get() {
        return transactionTime(this.expenseModel.date)
      },
      set(time) {
        this.expenseModel.date = replaceTransactionTime(this.expenseModel.date, time)
      },
    },
    user() {
      return store.state.auth.currentUser
    },
    ...mapState('utils', ['isMobile']),
    ...mapState('users', ['me']),
    ...mapState('vehicles', ['fuelUnitMasters', 'fuelTypeMasters', 'vehicles']),
    entryVehicles() {
      const vehicles = this.vehicles || []
      return vehicles.some(vehicle => vehicle.id === this.selectedVehicle.id)
        ? vehicles : [this.selectedVehicle, ...vehicles]
    },
  },
  watch: {
    selectedVehicle(vehicle, previous) {
      if (!vehicle || (previous && previous.id === vehicle.id) || this.expense.id) return
      if (this.me && this.me.id) this.expenseModel.userId = this.me.id
      this.expenseModel.distanceUnit = vehicleDistanceUnit(vehicle, this.me)
      this.expenseModel.odoReading = latestOdometer(vehicle, this.expenseModel.distanceUnit)
      this.odometerSuggestion = this.expenseModel.odoReading
      this.fetchVehicleUsers()
      this.refreshOdometerDefault()
    },
    quickEntry(entry) {
      this.processQuickEntry = !!entry
    },
  },
  mounted() {
    this.selectedVehicle = this.vehicle
    this.fetchVehicleUsers()
    if (!this.expense.id) {
      this.expenseModel = this.getEmptyExpense()
      this.expenseModel.userId = this.me.id
      this.odometerSuggestion = this.expenseModel.odoReading
      this.refreshOdometerDefault()
    }
  },
  methods: {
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
      return changeEntryDistanceUnit(this, 'expenseModel', unit, !!this.expense.id)
    },
    refreshOdometerDefault() {
      return refreshLatestOdometer(this, 'expenseModel', id => axios.get('/api/vehicles/' + id).then(response => response.data))
    },
    formatDate(date) {
      const finalFormat = this.me.dateFormat ? this.me.dateFormat : 'MM/dd/yyyy'
      return format(date, finalFormat)
    },
    getEmptyExpense() {
      return {
        vehicleId: this.selectedVehicle.id,
        amount: null,
        expenseType: '',
        distanceUnit: vehicleDistanceUnit(this.selectedVehicle, this.me),
        odoReading: latestOdometer(this.selectedVehicle, vehicleDistanceUnit(this.selectedVehicle, this.me)),
        date: new Date(),
        comments: '',
        userId: '',
      }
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
    createExpense() {
      if (this.tryingToCreate) return
      this.tryingToCreate = true
      this.expenseModel.vehicleId = this.selectedVehicle.id
      //   this.expenseModel.userId = this.me.id

      if (this.expense.id) {
        axios
          .put(`/api/vehicles/${this.selectedVehicle.id}/expenses/${this.expense.id}`, this.expenseModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('expensesavedsuccessfully'),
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
          .post(`/api/vehicles/${this.selectedVehicle.id}/expenses`, this.expenseModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('expensesavedsuccessfully'),
              type: 'is-success',
              duration: 3000,
            })
            this.expenseModel = this.getEmptyExpense()
            this.expenseModel.userId = this.me.id
            this.odometerSuggestion = this.expenseModel.odoReading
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
        <h1 class="title">{{ $t(expense.id ? 'entry.editexpense' : 'createexpense') }}</h1>
        <p class="subtitle">{{ selectedVehicle.nickname }} - {{ selectedVehicle.registration }}</p>
      </div>
      <div class="column is-one-third">
        <QuickEntryDisplay v-model="quickEntry" :user="user" :entry-id="$route.query.quickEntryId || ''" />
      </div>
    </div>
    <form class="transaction-form" @submit.prevent="createExpense">
      <b-field :label="$t('selectvehicle')">
        <b-select :value="selectedVehicle.id" :placeholder="$t('vehicle')" :aria-label="$t('selectvehicle')" required expanded :disabled="!!expense.id" @input="selectVehicle">
          <option v-for="option in entryVehicles" :key="option.id" :value="option.id">
            {{ option.nickname }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="$t('odometer')" class="entry-addons">
        <p class="control">
          <b-select :value="expenseModel.distanceUnit" @input="changeDistanceUnit" :aria-label="$t('distanceunit')" required>
            <option :value="0">{{ $t('unit.short.miles') }}</option>
            <option :value="1">{{ $t('unit.short.kilometers') }}</option>
          </b-select>
        </p>
        <p class="control is-expanded">
          <input id="expense-odometer" v-model.number="expenseModel.odoReading" class="input" type="number"
            inputmode="numeric" min="0" max="9007199254740991" step="1" :aria-label="$t('odometer')" required />
        </p>
      </b-field>
      <b-field :label="$t('expensetype') + `*`">
        <b-input v-model="expenseModel.expenseType" :aria-label="$t('expensetype')" expanded required></b-input>
      </b-field>

      <b-field :label="$t('totalamountpaid')" class="entry-addons">
        <p class="control">
          <span class="button is-static">{{ me.currency }}</span>
        </p>
        <p class="control is-expanded">
          <DecimalEntry id="expense-amount" v-model="expenseModel.amount" :aria-label="$t('totalamountpaid')" required />
        </p>
      </b-field>

      <div class="entry-context">
        <p class="entry-context-title">{{ $t('entry.context') }}</p>
      <b-field :label="$t('expenseby')">
        <b-select v-model="expenseModel.userId" :placeholder="$t('user')" required expanded :disabled="!!expense.id">
          <option v-for="option in users" :key="option.userId" :value="option.userId">
            {{ option.name }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="$t('expensedate')">
        <b-datepicker
          v-model="entryDate"
          :date-formatter="formatDate"
          :placeholder="$t('clicktoselect')"
          icon="calendar"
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
        <b-field :label="$t('details')">
          <b-input v-model="expenseModel.comments" type="textarea" expanded></b-input>
        </b-field>
      </fieldset>
      <b-field v-if="quickEntry">
        <b-switch v-model="processQuickEntry">{{ $t('markquickentryprocessed') }}</b-switch>
      </b-field>
      <div class="entry-form-actions mt-4">
        <b-button tag="button" native-type="submit" :disabled="tryingToCreate" :loading="tryingToCreate" type="is-primary" expanded>{{ $t('save') }}</b-button>
        <router-link class="button" :to="'/vehicles/' + selectedVehicle.id">{{ $t('back') }}</router-link>
      </div>
    </form>
  </Layout>
</template>
