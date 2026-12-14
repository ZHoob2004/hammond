<script>
import Layout from '@layouts/main.vue'
import axios from 'axios'
import store from '@state/store'
import { bulkUnitOptions, initialBulkFilters, bulkSelectedCounts } from '@utils/bulk-units'

export default {
  page: { title: 'Bulk edit units' },
  components: { Layout },
  props: { vehicle: { type: Object, required: true } },
  data() {
    return {
      filters: initialBulkFilters(this.$route.query),
      previewResult: null,
      previewRequest: null,
      selectedKeys: [],
      confirmed: false,
      busy: false,
      error: '',
      result: null,
      refreshFailed: false,
    }
  },
  computed: {
    unitOptions() {
      return bulkUnitOptions(this.filters.kind, this.filters.mode)
    },
    rows() {
      return this.previewResult ? this.previewResult.rows : []
    },
    selectedCounts() {
      return bulkSelectedCounts(this.rows, this.selectedKeys)
    },
    canPreview() {
      return this.filters.fromUnit !== this.filters.toUnit && !this.busy
    },
    canApply() {
      return !this.busy && this.confirmed && this.selectedKeys.length > 0 &&
        this.previewResult && JSON.stringify(this.filters) === JSON.stringify(this.previewRequest)
    },
    endpoint() {
      return '/api/vehicles/' + this.vehicle.id + '/bulk-units'
    },
  },
  watch: {
    filters: {
      deep: true,
      handler() {
        this.resetPreview()
        this.result = null
        this.error = ''
      },
    },
    selectedKeys() {
      this.confirmed = false
    },
  },
  methods: {
    resetPreview() {
      this.previewResult = null
      this.previewRequest = null
      this.selectedKeys = []
      this.confirmed = false
    },
    changeKind() {
      this.filters = initialBulkFilters({ kind: this.filters.kind, mode: this.filters.mode })
    },
    changeMode() {
      const { kind, mode, fromUnit, toUnit, fromDate, toDate } = this.filters
      this.filters = { ...initialBulkFilters({ kind, mode, from: fromUnit, to: toUnit }), fromDate, toDate }
    },
    unitLabel(unit) {
      const option = this.unitOptions.find(option => option.value === unit)
      return option ? this.$t('unit.long.' + option.key) : ''
    },
    displayDate(value) {
      const date = new Date(value)
      return Number.isNaN(date.getTime()) ? value : date.toISOString().slice(0, 19).replace('T', ' ')
    },
    errorMessage(error) {
      return error.response?.data?.errors?.bulkUnits || error.response?.data?.errors?.request || error.message
    },
    async preview() {
      if (!this.canPreview) return
      this.resetPreview()
      this.error = ''
      this.result = null
      this.busy = true
      const request = { ...this.filters }
      try {
        const { data } = await axios.post(this.endpoint + '/preview', request)
        if (JSON.stringify(this.filters) !== JSON.stringify(request)) return
        this.previewRequest = request
        this.previewResult = data
        this.selectedKeys = data.rows.map(row => row.key)
      } catch (error) {
        this.error = this.errorMessage(error)
      } finally {
        this.busy = false
      }
    },
    selectAll(value) {
      this.selectedKeys = value ? this.rows.map(row => row.key) : []
    },
    async apply() {
      if (!this.canApply) return
      this.busy = true
      this.error = ''
      this.refreshFailed = false
      try {
        const { data } = await axios.post(this.endpoint + '/apply', {
          ...this.previewRequest,
          previewToken: this.previewResult.previewToken,
          selectedKeys: [...this.selectedKeys],
        })
        this.resetPreview()
        this.result = data
        // Refresh cached history and statistics before returning to details.
        // The detail route also independently reloads the vehicle.
        try {
          await Promise.all([
            store.dispatch('vehicles/fetchVehicles'),
            store.dispatch('vehicles/fetchStatsByVehicleId', { vehicleId: this.vehicle.id, force: true }),
          ])
        } catch (error) {
          this.refreshFailed = true
        }
      } catch (error) {
        this.error = this.errorMessage(error)
        this.resetPreview()
      } finally {
        this.busy = false
      }
    },
  },
}
</script>

<template>
  <Layout>
    <div class="box">
      <h1 class="title">{{ $t('bulkunit.title') }}</h1>
      <p class="subtitle">{{ vehicle.nickname }} - {{ vehicle.registration }}</p>
      <router-link class="button" :to="{ name: 'vehicle-detail', params: { vehicleId: vehicle.id } }">{{ $t('back') }}</router-link>
      <div v-if="!vehicle.isOwner" class="notification is-danger mt-4">{{ $t('bulkunit.owneronly') }}</div>
      <template v-else>
        <p class="mt-4">{{ $t('bulkunit.description') }}</p>
        <form class="mt-4" @submit.prevent="preview">
          <fieldset :disabled="busy">
            <div class="columns is-multiline">
              <div class="column is-half">
                <label class="label" for="bulk-kind">{{ $t('bulkunit.kind') }}</label>
                <div class="select is-fullwidth">
                  <select id="bulk-kind" v-model="filters.kind" @change="changeKind">
                    <option value="fuel">{{ $t('fuelunit') }}</option>
                    <option value="odometer">{{ $t('odometer') }}</option>
                  </select>
                </div>
              </div>
              <div class="column is-half">
                <label class="label" for="bulk-mode">{{ $t('bulkunit.mode') }}</label>
                <div class="select is-fullwidth">
                  <select id="bulk-mode" v-model="filters.mode" @change="changeMode">
                    <option value="convert">{{ $t('bulkunit.convert') }}</option>
                    <option value="relabel">{{ $t('bulkunit.relabel') }}</option>
                  </select>
                </div>
              </div>
              <div class="column is-half">
                <label class="label" for="bulk-from">{{ $t('bulkunit.from') }}</label>
                <div class="select is-fullwidth">
                  <select id="bulk-from" v-model.number="filters.fromUnit">
                    <option v-for="option in unitOptions" :key="option.value" :value="option.value">{{ $t('unit.long.' + option.key) }}</option>
                  </select>
                </div>
              </div>
              <div class="column is-half">
                <label class="label" for="bulk-to">{{ $t('bulkunit.to') }}</label>
                <div class="select is-fullwidth">
                  <select id="bulk-to" v-model.number="filters.toUnit">
                    <option v-for="option in unitOptions" :key="option.value" :value="option.value">{{ $t('unit.long.' + option.key) }}</option>
                  </select>
                </div>
              </div>
              <div class="column is-half">
                <label class="label" for="bulk-start">{{ $t('bulkunit.startdate') }}</label>
                <input id="bulk-start" v-model="filters.fromDate" class="input" type="date">
              </div>
              <div class="column is-half">
                <label class="label" for="bulk-end">{{ $t('bulkunit.enddate') }}</label>
                <input id="bulk-end" v-model="filters.toDate" class="input" type="date">
              </div>
            </div>
            <p class="help mb-3">{{ $t(filters.mode === 'relabel' ? 'bulkunit.relabelhelp' : filters.kind === 'odometer' ? 'bulkunit.odometerhelp' : 'bulkunit.fuelhelp') }}</p>
            <button class="button is-primary" type="submit" :disabled="!canPreview">{{ $t('bulkunit.preview') }}</button>
          </fieldset>
        </form>
        <div v-if="error" class="notification is-danger mt-4" role="alert">{{ error }}</div>
        <div v-if="result" class="notification is-success mt-4" role="status">
          {{ $t('bulkunit.applied', result) }}
          <span v-if="refreshFailed">{{ $t('bulkunit.refreshfailed') }}</span>
        </div>
        <section v-if="previewResult" class="mt-5" aria-label="Unit correction preview">
          <h2 class="title is-5">{{ $t('bulkunit.preview') }}</h2>
          <p>{{ $t('bulkunit.matches', previewResult) }}</p>
          <p v-if="!rows.length" class="notification is-light mt-3">{{ $t('bulkunit.nomatches') }}</p>
          <template v-else>
            <div class="buttons mt-3">
              <button class="button is-small" :disabled="busy" type="button" @click="selectAll(true)">{{ $t('bulkunit.selectall') }}</button>
              <button class="button is-small" :disabled="busy" type="button" @click="selectAll(false)">{{ $t('bulkunit.selectnone') }}</button>
            </div>
            <div class="bulk-preview-table">
              <table class="table is-fullwidth is-striped">
                <thead>
                  <tr>
                    <th>{{ $t('bulkunit.selected') }}</th><th>{{ $t('bulkunit.record') }}</th><th>{{ $t('date') }} (UTC)</th>
                    <th>{{ $t('bulkunit.before') }}</th><th>{{ $t('bulkunit.after') }}</th><th>{{ $t('total') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in rows" :key="row.key">
                    <td><input v-model="selectedKeys" type="checkbox" :value="row.key" :disabled="busy" :aria-label="$t('bulkunit.selectrecord') + ' ' + row.key"></td>
                    <td>{{ $t(row.kind === 'fillup' ? 'bulkunit.fillup' : 'bulkunit.expense') }}</td>
                    <td>{{ displayDate(row.date) }}</td>
                    <template v-if="filters.kind === 'fuel'">
                      <td>{{ row.beforeQuantity }} {{ unitLabel(filters.fromUnit) }}<br>{{ row.currency }} {{ row.beforePrice }} / {{ unitLabel(filters.fromUnit) }}</td>
                      <td>{{ row.afterQuantity }} {{ unitLabel(filters.toUnit) }}<br>{{ row.currency }} {{ row.afterPrice }} / {{ unitLabel(filters.toUnit) }}</td>
                    </template>
                    <template v-else>
                      <td>{{ row.beforeReading }} {{ unitLabel(filters.fromUnit) }}</td>
                      <td>{{ row.afterReading }} {{ unitLabel(filters.toUnit) }}</td>
                    </template>
                    <td>{{ row.currency }} {{ row.totalAmount }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="mt-3" data-testid="bulk-selected-count">{{ $t('bulkunit.selection', selectedCounts) }}</p>
            <label class="checkbox mt-3">
              <input v-model="confirmed" type="checkbox" :disabled="busy || !selectedKeys.length" id="bulk-confirm">
              {{ $t('bulkunit.confirm') }}
            </label>
            <div class="mt-3">
              <button class="button is-danger" type="button" :disabled="!canApply" @click="apply">{{ $t('bulkunit.apply') }}</button>
            </div>
          </template>
        </section>
      </template>
    </div>
  </Layout>
</template>

<style scoped>
.bulk-preview-table {
  max-height: 28rem;
  overflow: auto;
}
.bulk-preview-table td, .bulk-preview-table th {
  white-space: nowrap;
}
</style>
