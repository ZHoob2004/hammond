import { format } from 'date-fns'
import { mileageTimeBounds } from './mileage-range'

const KM_PER_MILE = 1.609344
const labels = { mpg: 'MPG (US)', km_litre: 'km/L', litre_100km: 'L/100km' }

function normalizedOdometer(row, unit) {
  if (!Number.isFinite(row.odoReading) || row.odoReading < 0) return null
  if (row.distanceUnit !== 0 && row.distanceUnit !== 1) return null
  if (row.distanceUnit === unit) return row.odoReading
  return unit === 1 ? row.odoReading * KM_PER_MILE : row.odoReading / KM_PER_MILE
}

export function buildMileageChart(rows, mileageOption, axis, distanceUnit, range = { since: new Date(), allTime: true }) {
  const byTime = axis === 'time'
  const bounds = byTime ? mileageTimeBounds(rows, range) : null
  const distanceLabel = distanceUnit === 1 ? 'km' : 'mi'
  const points = rows
    .map(row => ({
      timestamp: Date.parse(row.date),
      odometer: normalizedOdometer(row, distanceUnit),
      // Legacy report uses zero for undefined economy. Never draw that as
      // measured zero MPG or zero consumption.
      y: Number.isFinite(row.mileage) && row.mileage > 0 ? row.mileage : null,
    }))
    .filter(point => Number.isFinite(point.timestamp) && (byTime
      ? point.timestamp >= bounds.min && point.timestamp <= bounds.max
      : point.odometer !== null))
    .sort((a, b) => a.timestamp - b.timestamp || (a.odometer ?? 0) - (b.odometer ?? 0))
  const data = []
  let previous = null
  for (const point of points) {
    const x = byTime ? point.timestamp : point.odometer
    // Preserve chronological observations, and break the line at an odometer
    // reset rather than drawing a backwards-travel segment.
    if (!byTime && previous !== null && x < previous) data.push({ x, y: null, timestamp: point.timestamp })
    data.push({ x, y: point.y, timestamp: point.timestamp })
    previous = x
  }
  const mileageLabel = labels[mileageOption] || labels.litre_100km
  return {
    data: {
      datasets: [{
        label: 'Mileage (' + mileageLabel + ')',
        data,
        steppedLine: false,
        fill: false,
        borderColor: '#3273dc',
        backgroundColor: '#3273dc',
        pointRadius: 3,
        pointHoverRadius: 5,
        lineTension: 0,
        spanGaps: false,
      }],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: { duration: 0 },
      responsiveAnimationDuration: 0,
      legend: { display: false },
      scales: {
        xAxes: [{
          type: 'linear',
          scaleLabel: { display: true, labelString: byTime ? 'Date' : 'Odometer (' + distanceLabel + ')' },
          ticks: {
            reverse: false,
            maxTicksLimit: byTime ? 4 : 5,
            // Keep both date endpoints visible, even when the dataset is empty.
            ...(byTime ? { ...bounds, autoSkip: false } : {}),
            callback: value => byTime ? format(new Date(value), 'MMM d, yy') : Number(value).toLocaleString(),
          },
        }],
        yAxes: [{
          scaleLabel: { display: true, labelString: mileageLabel },
          ticks: { maxTicksLimit: 6, beginAtZero: false },
        }],
      },
      tooltips: {
        callbacks: {
          title(items, chart) {
            const item = items[0]
            if (!item) return ''
            const point = chart.datasets[item.datasetIndex].data[item.index]
            return format(new Date(point.timestamp), 'MMM d, yyyy h:mm a')
          },
        },
      },
    },
  }
}
