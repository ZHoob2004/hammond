<script>
import currencyFormatter from 'currency-formatter'

import appConfig from '@src/app.config'
import Layout from '@layouts/main.vue'
import CreateQuickEntry from '@components/createQuickEntry.vue'
import StatsWidget from '@components/statsWidget.vue'
import { chunk } from 'lodash'

import { parseAndFormatDate } from '@utils/format-date'
import { latestOdometer } from '@utils/latest-odometer'
import { distanceUnitKey, vehicleDistanceUnit } from '@utils/distance-unit'
// import store from '@state/store'
import { mapGetters, mapState } from 'vuex'

export default {
  page: {
    title: 'Home',
    meta: [{ name: 'description', content: appConfig.description }],
  },
  components: { Layout, CreateQuickEntry, StatsWidget },
  props: {
    user: {
      type: Object,
      required: true,
    },
  },

  data: function() {
    return {
      myVehicles: [],

      tryingToCreate: false,
    }
  },
  computed: {
    ...mapState('users', ['me']),
    ...mapState('vehicles', ['vehicles']),
    ...mapState('utils', ['isMobile']),
    ...mapGetters('vehicles', ['unprocessedQuickEntries']),
    chunkedVehicles() {
      return chunk(this.myVehicles, 3)
    },
  },
  watch: {
    vehicles(vehicles) {
      this.myVehicles = vehicles
    },
  },
  mounted() {
    this.myVehicles = this.vehicles
  },
  methods: {
    formatVehicleOdometer(vehicle) {
      const unit = vehicleDistanceUnit(vehicle, this.me)
      const reading = latestOdometer(vehicle, unit)
      return reading === '' ? '' : reading + ' ' + this.$t('unit.short.' + distanceUnitKey(unit))
    },
    formatDate(date) {
      return parseAndFormatDate(date)
    },
    formatCurrency(number, currency) {
      return currencyFormatter.format(number, { code: currency || this.me.currency })
    },
  },
}
</script>

<template>
  <Layout>
    <b-notification v-if="myVehicles.length === 0" type="is-warning is-light" :closable="false">
      <div class="columns is-three-quarters">
        <div class="column">
          {{ $t('novehicles') }}
        </div>
        <div class="column is-one-quarter" :class="!isMobile ? 'has-text-right' : ''">
          <b-button type="is-warning" class="" tag="router-link" :to="`/vehicles/create`"
            >{{ $t('createnow') }}</b-button
          ></div
        >
      </div>
    </b-notification>
    <section class="home-vehicles">
      <div class="columns" :class="isMobile ? 'has-text-centered' : ''"
        ><div class="column is-three-quarters"> <h1 class="title">{{ $t('yourvehicles') }}</h1></div>
        <div class="column is-one-quarter buttons" :class="!isMobile ? 'has-text-right' : ''">
          <b-button type="is-primary" tag="router-link" :to="`/vehicles/create`"
            >{{ $t('addvehicle') }}</b-button
          >
        </div></div
      >

      <div v-if="myVehicles.length">
  <div v-for="chunk,index in chunkedVehicles" :key="index"  class="columns">
        <div v-for="vehicle in chunk" :key="vehicle.id" class="column is-4">
          <div class="card">
          <b-collapse animation="slide" :aria-id="'vehicle-summary-' + vehicle.id" :open="!isMobile">
            <template v-slot:trigger="props">
              <button type="button" class="card-header vehicle-summary-toggle"
                :aria-controls="'vehicle-summary-' + vehicle.id" :aria-expanded="String(props.open)">
                <span class="card-header-title">{{ vehicle.nickname }} - {{ vehicle.registration }}</span>
                <span class="card-header-icon">
                  <b-icon :icon="props.open ? 'angle-down' : 'angle-up'"></b-icon>
                </span>
              </button>
            </template>
            <div v-if="vehicle.fillups.length" class="card-content">
              <div class="content">
                <dl class="vehicle-summary">
                  <dt>{{ $t('lastfillup') }}</dt>
                  <dd>{{ formatDate(vehicle.fillups[0].date) }}<br />
                    {{ formatCurrency(vehicle.fillups[0].totalAmount, vehicle.fillups[0].currency) }}
                    ({{ vehicle.fillups[0].fuelQuantity }} {{ $t('unit.short.' + vehicle.fillups[0].fuelUnitDetail.key) }}
                    @ {{ formatCurrency(vehicle.fillups[0].perUnitPrice, vehicle.fillups[0].currency) }})
                  </dd>
                  <dt>{{ $t('odometer') }}</dt>
                  <dd>{{ formatVehicleOdometer(vehicle) }}</dd>
                </dl>
              </div>
            </div>
          </b-collapse>
            <footer class="card-footer">
              <router-link class="card-footer-item primary-entry" :to="`/vehicles/${vehicle.id}/fillup`">
                {{ $t('addfillup') }}
              </router-link>
              <router-link class="card-footer-item primary-entry" :to="`/vehicles/${vehicle.id}/expense`">
                {{ $t('addexpense') }}
              </router-link>
              <router-link class="card-footer-item" :to="'/vehicles/' + vehicle.id">
                {{ $t('details') }}
              </router-link>
            </footer>
          </div>
        </div>
        </div>
      </div>
    </section>
    <b-notification
      v-if="unprocessedQuickEntries.length"
      type="is-warning is-light"
      :closable="false"
    >
      <div class="columns">
        <div class="column">
          {{ $tc('unprocessedquickentries', unprocessedQuickEntries.length, { '0': unprocessedQuickEntries.length }) }}
        </div>
        <div class="column" :class="!isMobile ? 'has-text-right' : ''">
          <b-button type="is-warning" class="is-small" tag="router-link" :to="`/quickEntries`"
            >{{ $t('show') }}</b-button
          ></div
        >
      </div>
    </b-notification>
    <CreateQuickEntry class="mt-5" />
    <StatsWidget :user="me" />
  </Layout>
</template>

<style scoped>
.vehicle-summary-toggle {
  width: 100%;
  border: 0;
  background: transparent;
  font: inherit;
  cursor: pointer;
  text-align: left;
}
.vehicle-summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 0.5rem;
  overflow-wrap: anywhere;
}
.vehicle-summary dd {
  margin: 0;
}
</style>
