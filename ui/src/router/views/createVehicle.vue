<script>
import Layout from '@layouts/main.vue'
import DecimalEntry from '@components/decimalEntry.vue'
import { mapState } from 'vuex'
import axios from 'axios'
import store from '@state/store'
import { bulkDefaultOffers } from '@utils/bulk-units'

export default {
  page: {
    title: 'Create Vehicle',
  },
  components: { Layout, DecimalEntry },
  props: {
    vehicle: {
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
      showMore: false,
      myVehicles: [],
      vehicleModel: {},
      savedDefaults: null,
      bulkOffers: [],
    }
  },

  computed: {
    ...mapState('users', ['me']),
    ...mapState('vehicles', ['fuelUnitMasters', 'fuelTypeMasters', 'vehicles']),
  },
  watch: {},
  mounted() {
    if (!this.vehicle) {
      this.vehicleModel = this.getEmptyVehicle()
    } else {
      this.vehicleModel = this.getEmptyVehicle(this.vehicle)
    }
    this.myVehicles = this.vehicles
    this.savedDefaults = { fuelUnit: this.vehicleModel.fuelUnit, distanceUnit: this.vehicleModel.distanceUnit }
  },
  methods: {
    getEmptyVehicle(veh) {
      if (!veh || !veh.id) {
        return {
          fuelUnit: null,
          distanceUnit: null,
          fuelType: null,
          registration: '',
          vin: '',
          nickname: '',
          engineSize: null,
          make: '',
          model: '',
          yearOfManufacture: null,
        }
      } else {
        return {
          fuelUnit: veh.fuelUnit,
          distanceUnit: veh.distanceUnit ?? null,
          fuelType: veh.fuelType,
          registration: veh.registration,
          vin: veh.vin,
          nickname: veh.nickname,
          engineSize: veh.engineSize,
          make: veh.make,
          model: veh.model,
          yearOfManufacture: veh.yearOfManufacture,
        }
      }
    },
    createVehicle() {
      this.tryingToCreate = true
      this.vehicleModel.userId = this.me.id
      if (this.vehicle.id) {
        axios
          .put(`/api/vehicles/${this.vehicle.id}`, this.vehicleModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('vehiclesavedsuccessfully'),
              type: 'is-success',
              duration: 3000,
            })
            this.bulkOffers = bulkDefaultOffers(this.savedDefaults, this.vehicleModel, this.me.distanceUnit)
            this.savedDefaults = { fuelUnit: this.vehicleModel.fuelUnit, distanceUnit: this.vehicleModel.distanceUnit }
            store.dispatch('vehicles/fetchVehicles').catch(() => {})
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
            this.tryingToCreate = false
          })
      } else {
        axios
          .post(`/api/vehicles`, this.vehicleModel)
          .then((data) => {
            this.$buefy.toast.open({
              message: this.$t('vehiclesavedsuccessfully'),
              type: 'is-success',
              duration: 3000,
            })
            this.vehicleModel = this.getEmptyVehicle()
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
      <div class="column is-three-quarters">
        <h1 class="title">{{ $t(vehicle.id ? 'editvehicle' : 'createvehicle') }}</h1>
      </div>
      <div class="column is-one-quarter">
        <router-link tag="b-button" type="is-primary" :to="vehicle.id ? { name: 'vehicle-detail', params: { vehicleId: vehicle.id } } : '/'">
          {{ $t('back') }}
        </router-link>
      </div>
    </div>
    <form @submit.prevent="createVehicle">
      <b-field :label="$t('nickname') + `*`">
        <b-input v-model="vehicleModel.nickname" type="text" expanded required></b-input>
      </b-field>
      <b-field :label="$t('registration') + `*`">
        <b-input v-model="vehicleModel.registration" type="text" expanded required></b-input>
      </b-field>
      <b-field label="VIN">
        <b-input v-model="vehicleModel.vin" type="text" expanded></b-input>
      </b-field>
      <b-field :label="$t('fueltype') + `*`">
        <b-select v-model.number="vehicleModel.fuelType" :placeholder="$t('fueltype')" required expanded>
          <option v-for="(option, key) in fuelTypeMasters" :key="key" :value="key">
            {{ $t('fuel.' + option.key) }}
          </option>
        </b-select>
      </b-field>

      <b-field :label="$t('fuelunit') + `*`">
        <b-select v-model.number="vehicleModel.fuelUnit" :placeholder="$t('fuelunit')" required expanded>
          <option v-for="(option, key) in fuelUnitMasters" :key="key" :value="key">
            {{ $t('unit.long.' + option.key) }}
          </option>
        </b-select>
      </b-field>

      <b-field :label="$t('vehicleodometerunit')">
        <b-select v-model.number="vehicleModel.distanceUnit" expanded>
          <option :value="null">{{ $t('inheritdistanceunit') }}</option>
          <option :value="0">{{ $t('unit.long.miles') }}</option>
          <option :value="1">{{ $t('unit.long.kilometers') }}</option>
        </b-select>
      </b-field>
      <b-field :label="$t('make') + `*`">
        <b-input v-model="vehicleModel.make" type="text" required expanded></b-input>
      </b-field>
      <b-field :label="$t('model') + `*`">
        <b-input v-model="vehicleModel.model" type="text" required expanded></b-input>
      </b-field>
      <b-field :label="$t('yearmanufacture') + `*`">
        <input id="vehicle-year" v-model.number="vehicleModel.yearOfManufacture" class="input" type="number" inputmode="numeric" step="1" min="0" :aria-label="$t('yearmanufacture')" />
      </b-field>
      <b-field :label="$t('enginesize')">
        <DecimalEntry id="vehicle-engine-size" v-model="vehicleModel.engineSize" :aria-label="$t('enginesize')" />
      </b-field>

      <br />
      <b-field>
        <b-button
          tag="button"
          native-type="submit"
          :disabled="tryingToCreate || !me"
          type="is-primary"
          expanded
        >
          <BaseIcon v-if="tryingToCreate" name="sync" spin />
          <span>{{ $t('save') }}</span>
        </b-button>
        <p v-if="authError">
          {{ $t('loginerror') }}
        </p>
      </b-field>
    </form>
    <section v-if="vehicle.id && vehicle.isOwner" class="box mt-4">
      <h2 class="title is-5">{{ $t('bulkunit.title') }}</h2>
      <p>{{ $t('bulkunit.defaulthelp') }}</p>
      <div class="buttons mt-3">
        <router-link class="button" :to="{ name: 'vehicle-bulk-units', params: { vehicleId: vehicle.id } }">
          {{ $t('bulkunit.title') }}
        </router-link>
        <router-link
          v-for="offer in bulkOffers" :key="offer.kind" class="button is-link"
          :to="{ name: 'vehicle-bulk-units', params: { vehicleId: vehicle.id }, query: offer }"
        >
          {{ $t(offer.kind === 'fuel' ? 'bulkunit.offerfuel' : 'bulkunit.offerodometer') }}
        </router-link>
      </div>
    </section>
  </Layout>
</template>
