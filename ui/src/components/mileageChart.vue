<script>
import { Line } from 'vue-chartjs'
import axios from 'axios'
import { buildMileageChart } from '@utils/mileage-chart'
import { vehicleDistanceUnit } from '@utils/distance-unit'

export default {
  extends: Line,
  props: {
    vehicle: { type: Object, required: true },
    since: { type: Date, required: true },
    allTime: { type: Boolean, default: false },
    user: { type: Object, required: true },
    mileageOption: { type: String, default: 'litre_100km' },
    axis: { type: String, default: 'distance' },
  },
  data() {
    return { chartData: [], requestSerial: 0 }
  },
  computed: {
    requestKey() {
      return [this.vehicle.id, this.since.getTime(), this.mileageOption].join('|')
    },
    distanceUnit() {
      return vehicleDistanceUnit(this.vehicle, this.user)
    },
  },
  watch: {
    requestKey() {
      this.fetchMileage()
    },
    axis() {
      this.showChart()
    },
    distanceUnit() {
      this.showChart()
    },
  },
  mounted() {
    this.fetchMileage()
  },
  beforeDestroy() {
    this.requestSerial++
  },
  methods: {
    showChart() {
      const { data, options } = buildMileageChart(this.chartData, this.mileageOption, this.axis, this.distanceUnit, {
        since: this.since,
        allTime: this.allTime,
        fillups: this.vehicle?.fillups || [],
      })
      this.renderChart(data, options)
    },
    async fetchMileage() {
      const serial = ++this.requestSerial
      this.chartData = []
      try {
        const response = await axios.get('/api/vehicles/' + this.vehicle.id + '/mileage', {
          params: { since: this.since, mileageOption: this.mileageOption },
        })
        if (serial !== this.requestSerial) return
        this.chartData = response.data || []
      } catch (err) {
        if (serial !== this.requestSerial) return
        console.log(err)
      }
      this.showChart()
    },
  },
}
</script>
