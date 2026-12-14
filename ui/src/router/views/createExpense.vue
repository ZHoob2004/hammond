<script>
import { latestOdometer, refreshLatestOdometer, changeEntryDistanceUnit } from '@utils/latest-odometer'
import { vehicleDistanceUnit } from '@utils/distance-unit'
import Layout from '@layouts/main.vue'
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
  components: { Layout, QuickEntryDisplay },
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
      showMore: false,
      quickEntry: null,
      myVehicles: [],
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
  },
  watch: {
    selectedVehicle(vehicle, previous) {
      if (!vehicle || (previous && previous.id === vehicle.id) || this.expense.id) return
      this.expenseModel.distanceUnit = vehicleDistanceUnit(vehicle, this.me)
      this.expenseModel.odoReading = latestOdometer(vehicle, this.expenseModel.distanceUnit)
      this.odometerSuggestion = this.expenseModel.odoReading
      this.fetchVehicleUsers()
      this.refreshOdometerDefault()
    },
    quickEntry: function(newOne, old) {
      if (old == null && newOne !== null) {
        this.processQuickEntry = true
      }
    },
  },
  mounted() {
    this.myVehicles = this.vehicles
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
    fetchVehicleUsers() {
      store
        .dispatch('vehicles/fetchUsersByVehicleId', { vehicleId: this.selectedVehicle.id })
        .then((data) => {
          this.users = data
        })
        .catch((err) => console.log(err))
    },
    createExpense() {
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
            if (this.processQuickEntry) {
              store.dispatch('vehicles/setQuickEntryAsProcessed', { id: this.quickEntry.id }).then((data) => {})
            }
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
            if (this.processQuickEntry) {
              store.dispatch('vehicles/setQuickEntryAsProcessed', { id: this.quickEntry.id }).then((data) => {
                this.quickEntry = null
              })
            }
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
        <h1 class="title">{{ $t('createexpense') }}</h1>
        <h1 class="subtitle">
          {{ [selectedVehicle.nickname, selectedVehicle.registration, selectedVehicle.make, selectedVehicle.model].join(' | ') }}
        </h1>
      </div>
      <div class="column is-one-thirds">
        <QuickEntryDisplay v-model="quickEntry" :user="user" />
      </div>
    </div>
    <form @submit.prevent="createExpense">
      <b-field :label="$t('selectvehicle')">
        <b-select v-model="selectedVehicle" :placeholder="$t('vehicle')" required expanded :disabled="expense.id">
          <option v-for="option in myVehicles" :key="option.id" :value="option">
            {{ option.nickname }}
          </option>
        </b-select>
      </b-field>
      <b-field :label="$t('expenseby')">
        <b-select v-model="expenseModel.userId" :placeholder="$t('user')" required expanded :disabled="expense.id">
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
        <input v-model="entryTime" class="input" type="time" step="1" required />
      </b-field>
      <b-field :label="$t('expensetype') + `*`">
        <b-input v-model="expenseModel.expenseType" expanded required></b-input>
      </b-field>

      <b-field :label="$t('totalamountpaid')">
        <p class="control">
          <span class="button is-static">{{ me.currency }}</span>
        </p>
        <b-input v-model.number="expenseModel.amount" type="number" min="0" expanded step=".001" required></b-input>
      </b-field>
      <b-field :label="$t('odometer')">
        <p class="control">
          <b-select :value="expenseModel.distanceUnit" @input="changeDistanceUnit" required>
            <option :value="0">{{ $t('unit.short.miles') }}</option>
            <option :value="1">{{ $t('unit.short.kilometers') }}</option>
          </b-select>
        </p>
        <b-input v-model.number="expenseModel.odoReading" type="number" min="0" expanded required></b-input>
      </b-field>

      <b-field>
        <b-switch v-model="showMore">{{ $t('fillmoredetails') }}</b-switch>
      </b-field>
      <fieldset v-if="showMore">
        <b-field :label="$t('details')">
          <b-input v-model="expenseModel.comments" type="textarea" expanded></b-input>
        </b-field>
      </fieldset>
      <b-field>
        <b-switch v-if="quickEntry" v-model="processQuickEntry">{{ $t('markquickentryprocessed') }}</b-switch>
      </b-field>
      <br />
      <b-field>
        <b-button tag="button" native-type="submit" :value="$t('save')" :disabled="tryingToCreate" type="is-primary" label="Create Expense" expanded/> 
      </b-field>
    </form>
  </Layout>
</template>
