<script>
import Layout from '@layouts/main.vue'
import { parseAndFormatDateTime } from '@utils/format-date'
import { mapState } from 'vuex'
import { mileageStartDate } from '@utils/mileage-range'
import { distanceUnitKey } from '@utils/distance-unit'
import { FUEL_ECONOMY_OPTIONS, fuelEconomyFormat, formatFuelEconomy } from '@utils/fuel-economy'
import axios from 'axios'
import currencyFormatter from 'currency-formatter'
import store from '@state/store'
import ShareVehicle from '@components/shareVehicle.vue'
import MileageChart from '@components/mileageChart.vue'

export default {
  page() {
    return {
      title: this.vehicle.nickname,
      meta: [
        {
          name: 'description',
          content: `The vehicle profile for ${this.vehicle.nickname}.`,
        },
      ],
    }
  },
  components: { Layout, MileageChart },
  props: {
    vehicle: {
      type: Object,
      required: true,
    },
  },
  data: function() {
    return {
      fillups: [],
      expenses: [],
      attachments: [],
      showAttachmentForm: false,
      file: null,
      tryingToUpload: false,
      title: '',
      stats: null,
      economyTotals: null,
      economySerial: 0,
      users: [],
      dateRangeOptions: [
        { label: this.$t('thisweek'), value: 'this_week' },
        { label: this.$t('thismonth'), value: 'this_month' },
        { label: this.$tc('pastxdays', 30), value: 'past_30_days' },
        { label: this.$tc('pastxmonths', 3), value: 'past_3_months' },
        { label: this.$t('thisyear'), value: 'this_year' },
        { label: this.$t('alltime'), value: 'all_time' },
      ],
      dateRangeOption: 'past_30_days',
      mileageOptions: FUEL_ECONOMY_OPTIONS,
      mileageOverride: null,
      mileageAxis: 'distance',
    }
  },
  computed: {
    ...mapState('users', ['me']),
    ...mapState('auth', ['currentUser']),
    ...mapState('utils', ['isMobile']),
    mileageOption: {
      get() {
        if (this.mileageOverride && this.mileageOverride.vehicleId === this.vehicle.id) {
          return this.mileageOverride.format
        }
        return fuelEconomyFormat(this.me?.fuelEconomyFormat)
      },
      set(format) {
        this.mileageOverride = { vehicleId: this.vehicle.id, format: fuelEconomyFormat(format) }
      },
    },
    mileageSince() {
      return this.getStartDate()
    },
    averageFuelEconomy() {
      return formatFuelEconomy(this.economyTotals, this.me?.fuelEconomyFormat)
    },
    summaryObject() {
      if (this.stats == null) {
        return []
      }
      return this.stats.map((x) => {
        return [
          {
            label: this.$t('currency'),
            value: x.currency,
          },
          {
            label: this.$t('totalexpenses'),
            value: this.formatCurrency(x.expenditureTotal, x.currency),
          },
          {
            label: this.$t('fillupcost'),
            value: `${this.formatCurrency(x.expenditureFillups, x.currency)} (${x.countFillups})`,
          },
          {
            label: this.$t('otherexpenses'),
            value: `${this.formatCurrency(x.expenditureExpenses, x.currency)} (${x.countExpenses})`,
          },
          {
            label: this.$t('avgfillupexpense'),
            value: `${this.formatCurrency(x.avgFillupCost, x.currency)}`,
          },
          {
            label: this.$t('avgfillupqty'),
            value: x.fuelAveragesAvailable === false ? '—' : `${x.avgFuelQty} ${this.$t('unit.short.' + this.vehicle.fuelUnitDetail.key)}`,
          },
          {
            label: this.$t('avgfuelcost'),
            value: x.fuelAveragesAvailable === false ? '—' : this.$t('per', {
              0: this.formatCurrency(x.avgFuelPrice, x.currency),
              1: this.$t('unit.short.' + this.vehicle.fuelUnitDetail.key),
            }),
          },
          {
            label: this.$t('economy.average'),
            value: this.averageFuelEconomy,
            testId: 'average-fuel-economy',
            description: this.$t('alltime') + (this.economyTotals && this.economyTotals.intervals
              ? ' · ' + this.$t('economy.intervals', { count: this.economyTotals.intervals }) : ''),
          },
        ]
      })
    },
  },

  watch: {
    'vehicle.id'() {
      this.fetchFuelEconomy()
    },
  },
  beforeDestroy() {
    this.economySerial++
  },
  mounted() {
    this.fetchFuelEconomy()
    this.fetchFillups()
    this.fetchExpenses()

    this.fetchAttachments()
    this.fetchVehicleStats()
    this.fetchVehicleUsers()
  },
  methods: {
    distanceUnitKey,
    async fetchFuelEconomy() {
      const serial = ++this.economySerial
      const id = this.vehicle.id
      this.economyTotals = null
      try {
        const { data } = await axios.get('/api/vehicles/' + id + '/fuel-economy')
        if (serial === this.economySerial && this.vehicle.id === id) this.economyTotals = data
      } catch (error) {
        if (serial === this.economySerial) console.log(error)
      }
    },
    fetchAttachments() {
      store
        .dispatch('vehicles/fetchAttachmentsByVehicleId', { vehicleId: this.vehicle.id })
        .then((data) => {
          this.attachments = data
        })
        .catch((err) => console.log(err))
    },
    fetchFillups() {
      axios
        .get(`/api/vehicles/${this.vehicle.id}/fillups`)
        .then((response) => {
          this.fillups = response.data
        })
        .catch((err) => console.log(err))
    },

    fetchExpenses() {
      axios
        .get(`/api/vehicles/${this.vehicle.id}/expenses`)
        .then((response) => {
          this.expenses = response.data
        })
        .catch((err) => console.log(err))
    },

    fetchVehicleStats() {
      store
        .dispatch('vehicles/fetchStatsByVehicleId', { vehicleId: this.vehicle.id })
        .then((data) => {
          this.stats = data
        })
        .catch((err) => console.log(err))
    },
    fetchVehicleUsers() {
      store
        .dispatch('vehicles/fetchUsersByVehicleId', { vehicleId: this.vehicle.id })
        .then((data) => {
          this.users = data
        })
        .catch((err) => console.log(err))
    },
    deleteFillup(fillupId) {
      var sure = confirm('This will delete this fillup. This step cannot be reversed. Are you sure?')
      if (sure) {
        store
          .dispatch('vehicles/deleteFillupById', { vehicleId: this.vehicle.id, fillupId: fillupId })
          .then((data) => {
            this.fetchVehicleStats()
            this.fetchFillups()
            this.fetchFuelEconomy()
          })
          .catch((err) => console.log(err))
      }
    },
    deleteExpense(expenseId) {
      var sure = confirm('This will delete this expense. This step cannot be reversed. Are you sure?')
      if (sure) {
        store
          .dispatch('vehicles/deleteExpenseById', { vehicleId: this.vehicle.id, expenseId: expenseId })
          .then((data) => {
            this.fetchVehicleStats()
            this.fetchExpenses()
          })
          .catch((err) => console.log(err))
      }
    },
    deleteVehicle() {
      var sure = confirm(
        'This will delete all the expenses and fillups related with this vehicle as well. This step cannot be reversed. Are you sure?'
      )
      if (sure) {
        axios
          .delete(`/api/vehicles/${this.vehicle.id}`)
          .then((data) => {
            this.$buefy.toast.open({
              message: 'Vehicle Deleted Successfully',
              type: 'is-success',
              duration: 3000,
            })
            this.$router.push('/')
          })
          .catch((ex) => {
            this.$buefy.toast.open({
              duration: 5000,
              message: ex.message,
              position: 'is-bottom',
              type: 'is-danger',
            })
          })
          .finally(() => {})
      }
    },
    addAttachment() {
      if (this.file == null) {
        return
      }
      this.tryingToUpload = true

      const formData = new FormData()
      formData.append('file', this.file, this.file.name)
      formData.append('title', this.title)
      axios.post(`/api/vehicles/${this.vehicle.id}/attachments`, formData)
        .then((data) => {
          this.$buefy.toast.open({
            message: 'File uploaded Successfully',
            type: 'is-success',
            duration: 3000,
          })
          this.file = null
          this.title = ''
          this.fetchAttachments()
        })
        .catch((ex) => {
          this.$buefy.toast.open({
            duration: 5000,
            message: ex.message,
            position: 'is-bottom',
            type: 'is-danger',
          })
        })
        .finally(() => {
          this.tryingToUpload = false
        })
    },
    async downloadAttachment(attachment) {
      try {
        const { data } = await axios.get('/api/attachments/' + encodeURIComponent(attachment.id) + '/file', { responseType: 'blob' })
        const url = URL.createObjectURL(data)
        const link = document.createElement('a')
        link.href = url
        link.download = attachment.originalName
        document.body.appendChild(link)
        link.click()
        link.remove()
        setTimeout(() => URL.revokeObjectURL(url), 1000)
      } catch (error) {
        this.$buefy.toast.open({ message: error.message, type: 'is-danger', duration: 5000 })
      }
    },
    formatDate(date) {
      return parseAndFormatDateTime(date)
    },
    formatCurrency(number, currencyCode) {
      if (!currencyCode) {
        currencyCode = this.me.currency
      }
      return currencyFormatter.format(number, { code: currencyCode })
    },
    columnTdAttrs(row, column) {
      return null
    },
    hiddenDesktop(row, column) {
      return {
        class: 'is-hidden-desktop',
      }
    },
    hiddenMobile(row, column) {
      return {
        class: 'is-hidden-mobile',
      }
    },
    showShareVehicleModal() {
      this.$buefy.modal.open({
        parent: this,
        component: ShareVehicle,
        hasModalCard: false,
        props: { vehicle: this.vehicle },
        onCancel: (x) => {
          this.fetchVehicleUsers()
        },
      })
    },
    getStartDate() {
      return mileageStartDate(this.dateRangeOption)
    },
  },
}
</script>

<template>
  <Layout>
    <div class="columns box vehicle-header">
      <div class="column is-one-half" :class="isMobile ? 'has-text-centered' : ''">
        <p class="title">{{ vehicle.nickname }} - {{ vehicle.registration }}</p>
        <p class="subtitle">
          {{ [vehicle.make, vehicle.model, $t('fuel.' + vehicle.fuelTypeDetail.key)].join(' | ') }}

          <template v-if="me && users.length > 1">
            | {{ $t('sharedwith') }} :
            {{
              users
                .map((x) => {
                  if (x.userId === me.id) {
                    return $t('you')
                  } else {
                    return x.name
                  }
                })
                .join(', ')
            }}
          </template>
        </p>
      </div>
      <div :class="(!isMobile ? 'has-text-right buttons ' : '') + 'column is-one-half vehicle-actions'">
        <b-button type="is-primary" tag="router-link" :to="`/vehicles/${vehicle.id}/fillup`">{{ $t('addfillup') }}</b-button>
        <b-button type="is-primary" tag="router-link" :to="`/vehicles/${vehicle.id}/expense`">{{ $t('addexpense') }}</b-button>
        <b-button
          v-if="vehicle.isOwner"
          tag="router-link"
          :title="$t('editvehicle')"
          :to="{
            name: 'vehicle-edit',
            params: { vehicleId: vehicle.id },
          }"
        >
          <b-icon pack="fas" icon="edit" type="is-info"></b-icon>
          <span>{{ $t('editvehicle') }}</span>
        </b-button>
        <b-button v-if="vehicle.isOwner" tag="router-link" :to="{ name: 'vehicle-bulk-units', params: { vehicleId: vehicle.id } }">
          {{ $t('bulkunit.title') }}
        </b-button>
        <b-button v-if="vehicle.isOwner" :title="$t('sharevehicle')" :aria-label="$t('sharevehicle')" @click="showShareVehicleModal">
          <b-icon pack="fas" icon="user-friends" type="is-info"> </b-icon
        ></b-button>
        <b-button v-if="vehicle.isOwner" :title="$t('deletevehicle')" :aria-label="$t('deletevehicle')" @click="deleteVehicle">
          <b-icon pack="fas" icon="trash" type="is-danger"> </b-icon
        ></b-button>
      </div>
    </div>
    <div v-for="(currencyLevel, index) in summaryObject" :key="index" class="level box mobile-summary vehicle-summary-grid">
      <div v-for="item in currencyLevel" :key="item.label" class="level-item has-text-centered"
        :data-testid="item.testId" :title="item.description">
        <div>
          <p class="heading">{{ item.label }}</p>
          <p class="title is-4" :data-testid="item.testId ? item.testId + '-value' : null"
            :aria-label="item.description ? item.value + ' (' + item.description + ')' : null">{{ item.value }}</p>
        </div>
      </div>
    </div>
    <div class="box">
      <h1 class="title is-4">{{ $t('pastfillups') }}</h1>

      <b-table :data="fillups" hoverable mobile-cards paginated per-page="10">
        <b-table-column v-slot="props" field="date" :label="$t('date')" :td-attrs="columnTdAttrs" sortable date>
          {{ formatDate(props.row.date) }}
        </b-table-column>
        <b-table-column v-slot="props" field="fuelSubType" :label="$t('fuelsubtype')" :td-attrs="columnTdAttrs">
          {{ props.row.fuelSubType }}
        </b-table-column>
        <b-table-column v-slot="props" field="fuelQuantity" :label="$t('quantity')" :td-attrs="hiddenMobile" numeric>
          {{ `${props.row.fuelQuantity} ${$t('unit.short.' + props.row.fuelUnitDetail.key)}` }}
        </b-table-column>
        <b-table-column
          v-slot="props"
          field="perUnitPrice"
          :label="$t('entry.unitprice')"
          :td-attrs="hiddenMobile"
          numeric
          sortable
        >
          {{ formatCurrency(props.row.perUnitPrice, props.row.currency) }} / {{ $t('unit.short.' + props.row.fuelUnitDetail.key) }}
        </b-table-column>
        <b-table-column v-if="isMobile" v-slot="props" field="totalAmount" :label="$t('total')" :td-attrs="hiddenDesktop" sortable numeric>
          {{ formatCurrency(props.row.totalAmount, props.row.currency) }} ({{ props.row.fuelQuantity }} {{ $t('unit.short.' + props.row.fuelUnitDetail.key) }} @
          {{ formatCurrency(props.row.perUnitPrice, props.row.currency) }})
        </b-table-column>
        <b-table-column v-if="!isMobile" v-slot="props" field="totalAmount" :label="$t('total')" :td-attrs="hiddenMobile" sortable numeric>
          {{ `${formatCurrency(props.row.totalAmount, props.row.currency)}` }}
        </b-table-column>
        <b-table-column v-slot="props" width="20" field="isTankFull" :label="$t('fulltank')" :td-attrs="hiddenMobile">
          <b-icon pack="fas" :icon="props.row.isTankFull ? 'check' : 'times'" type="is-info"> </b-icon>
        </b-table-column>
        <b-table-column v-slot="props" field="odoReading" :label="$t('odometer')" :td-attrs="columnTdAttrs" numeric>
          {{ `${props.row.odoReading} ${$t('unit.short.' + distanceUnitKey(props.row.distanceUnit))}` }}
        </b-table-column>
        <b-table-column v-slot="props" field="fillingStation" :label="$t('gasstation')" :td-attrs="hiddenMobile">
          {{ `${props.row.fillingStation}` }}
        </b-table-column>
        <b-table-column v-slot="props" field="userId" :label="$t('by')" :td-attrs="hiddenMobile">
          {{ `${props.row.user.name}` }}
        </b-table-column>
        <b-table-column v-slot="props">
          <b-button
            type="is-ghost"
            tag="router-link"
            :title="$t('entry.editfillup')"
            :aria-label="$t('entry.editfillup')"
            :to="{
              name: 'vehicle-edit-fillup',
              params: { fillupId: props.row.id, vehicleId: vehicle.id },
            }"
          >
            <b-icon pack="fas" icon="edit" type="is-info"> </b-icon
          ></b-button>
          <b-button 
            type="is-ghost"
            :title="$t('deletefillup')" :aria-label="$t('deletefillup')"
             @click="deleteFillup(props.row.id)">
            <b-icon pack="fas" icon="trash" type="is-danger"> </b-icon
          ></b-button>
        </b-table-column>
        <template v-slot:empty> {{ $t('nofillups') }}</template>
      </b-table>
    </div>
    <br />
    <div class="box">
      <h1 class="title is-4">{{ $t('expenses') }}</h1>

      <b-table :data="expenses" hoverable mobile-cards paginated per-page="10">
        <b-table-column v-slot="props" field="date" :label="$t('date')" :td-attrs="columnTdAttrs" date>
          {{ formatDate(props.row.date) }}
        </b-table-column>
        <b-table-column v-slot="props" field="expenseType" :label="$t('expensetype')">
          {{ `${props.row.expenseType}` }}
        </b-table-column>

        <b-table-column v-slot="props" field="amount" :label="$t('total')" :td-attrs="columnTdAttrs" sortable numeric>
          {{ `${formatCurrency(props.row.amount, props.row.currency)}` }}
        </b-table-column>

        <b-table-column v-slot="props" field="odoReading" :label="$t('odometer')" :td-attrs="columnTdAttrs" numeric>
          {{ `${props.row.odoReading} ${$t('unit.short.' + distanceUnitKey(props.row.distanceUnit))}` }}
        </b-table-column>

        <b-table-column v-slot="props" field="userId" :label="$t('by')" :td-attrs="columnTdAttrs">
          {{ `${props.row.user.name}` }}
        </b-table-column>
        <b-table-column v-slot="props">
          <b-button
            type="is-ghost"
            tag="router-link"
            :title="$t('entry.editexpense')"
            :aria-label="$t('entry.editexpense')"
            :to="{
              name: 'vehicle-edit-expense',
              params: { expenseId: props.row.id, vehicleId: vehicle.id },
            }"
          >
            <b-icon pack="fas" icon="edit" type="is-info"> </b-icon
          ></b-button>
          <b-button type="is-ghost" :title="$t('deleteexpense')" :aria-label="$t('deleteexpense')" @click="deleteExpense(props.row.id)">
            <b-icon pack="fas" icon="trash" type="is-danger"> </b-icon
          ></b-button>
        </b-table-column>
        <template v-slot:empty> {{ $t('noexpenses') }}</template>
      </b-table>
    </div>
    <br />
    <div class="box">
      <div class="columns">
        <div class="column is-three-quarters">
          <h1 class="title is-4">{{ $t('attachments') }}</h1></div
        >
        <div class="column buttons">
          <b-button type="is-primary" @click="showAttachmentForm = true">
            {{ $t('addattachment') }}
          </b-button>
        </div>
      </div>
      <div v-if="showAttachmentForm" class="box">
        <div class="columns">
          <div class="column"></div>
          <div class="column is-two-thirds">
            <form @submit.prevent="addAttachment">
              <b-field :grouped="!isMobile">
                <b-field class="file is-primary" :class="{ 'has-name': !!file }">
                  <b-upload v-model="file" class="file-label" required>
                    <span class="file-cta">
                      <b-icon class="file-icon" icon="upload"></b-icon>
                      <span class="file-label">{{ $t('choosefile') }}</span>
                    </span>
                    <span v-if="file" class="file-name" :class="isMobile ? 'file-name-mobile' : 'file-name-desktop'">
                      {{ file.name }}
                    </span>
                  </b-upload>
                </b-field>
                <b-field>
                  <b-input v-model="title" required :placeholder="$t('labelforfile')"></b-input>
                </b-field>

                <b-field class="buttons">
                  <b-button tag="button" native-type="submit" :disabled="tryingToUpload" type="is-primary" label="Upload File" value="Upload File">
                  </b-button>
                  <b-button
                    tag="button"
                    native-type="submit"
                    :disabled="tryingToUpload"
                    type="is-danger"
                    label="Cancel"
                    value="Cancel"
                    @click="showAttachmentForm = false"
                  >
                  </b-button>
                </b-field>
              </b-field>
            </form>
          </div>
        </div>
      </div>

      <b-table :data="attachments" hoverable mobile-cards>
        <b-table-column v-slot="props" field="title" :label="$t('title')" :td-attrs="columnTdAttrs">
          {{ `${props.row.title}` }}
        </b-table-column>

        <b-table-column v-slot="props" field="originalName" :label="$t('name')" :td-attrs="columnTdAttrs">
          {{ `${props.row.originalName}` }}
        </b-table-column>
        <b-table-column v-slot="props" field="id" :label="$t('download')" :td-attrs="columnTdAttrs">
          <b-button :aria-label="$t('download')" @click="downloadAttachment(props.row)">
            <b-icon type="is-primary" icon="download"></b-icon>
          </b-button>
        </b-table-column>
        <template v-slot:empty> {{ $t('noattachments') }}</template>
      </b-table>
    </div>
    <div class="box mileage-statistics">
      <h1 class="title">{{ $t('statistics') }}</h1>
      <div class="mileage-controls">
        <b-field label="Fuel economy">
          <b-select v-model="mileageOption" expanded>
            <option v-for="option in mileageOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </b-select>
        </b-field>
        <b-field :label="$t('date')">
          <b-select v-model="dateRangeOption" expanded>
            <option v-for="option in dateRangeOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </b-select>
        </b-field>
        <b-field label="Horizontal axis">
          <b-select v-model="mileageAxis" expanded>
            <option value="distance">{{ $t('odometer') }}</option>
            <option value="time">{{ $t('date') }}</option>
          </b-select>
        </b-field>
      </div>
      <MileageChart
        v-if="me"
        class="mileage-chart-frame"
        :vehicle="vehicle"
        :since="mileageSince"
        :all-time="dateRangeOption === 'all_time'"
        :user="me"
        :mileage-option="mileageOption"
        :axis="mileageAxis"
      />
    </div>
  </Layout>
</template>

<style>
/* Match the eight statistics to complete rows at each viewport width. */
.vehicle-summary-grid.level {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.75rem;
}
.vehicle-summary-grid.level .level-item {
  min-width: 0;
  margin: 0;
}
.vehicle-summary-grid .level-item > div {
  min-width: 0;
  max-width: 100%;
}
.vehicle-summary-grid .heading {
  overflow-wrap: anywhere;
}
@media screen and (max-width: 768px) {
  .vehicle-summary-grid.level {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media screen and (min-width: 1408px) {
  .vehicle-summary-grid.level {
    grid-template-columns: repeat(8, minmax(0, 1fr));
  }
}
.mileage-statistics {
  min-width: 0;
}
.mileage-controls {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.75rem;
  margin-bottom: 0.75rem;
}
.mileage-controls .field {
  min-width: 0;
  margin-bottom: 0;
}
.mileage-chart-frame {
  position: relative;
  width: 100%;
  min-width: 0;
  max-width: 100%;
  height: 300px;
  height: clamp(230px, 42vw, 340px);
  overflow: hidden;
}
@media (max-width: 600px) {
  .mileage-controls {
    grid-template-columns: minmax(0, 1fr);
  }
  .mileage-statistics {
    padding: 0.75rem;
  }
}
</style>
