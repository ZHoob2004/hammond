// Physical fuel conversion is limited to compatible volume units.
// Explicit metadata corrections can repair any known fuel-unit label.
export const VOLUME_UNITS = [0, 1, 2]
const UNIT_KEYS = { fuel: ['litre', 'gallon', 'usgallon', 'kilogram', 'kilowatthour', 'minutes'], odometer: ['miles', 'kilometers'] }

export function bulkUnitOptions(kind, mode = 'convert') {
  const keys = UNIT_KEYS[kind] || []
  return (kind === 'fuel' && mode !== 'relabel' ? keys.slice(0, 3) : keys).map((key, value) => ({ key, value }))
}

export function initialBulkFilters(query = {}) {
  const kind = query.kind === 'odometer' ? 'odometer' : 'fuel'
  const mode = query.mode === 'relabel' ? 'relabel' : 'convert'
  const values = bulkUnitOptions(kind, mode).map(option => option.value)
  const from = query.from == null || query.from === '' ? NaN : Number(query.from)
  const to = query.to == null || query.to === '' ? NaN : Number(query.to)
  const fromUnit = values.includes(from) ? from : kind === 'fuel' ? 1 : 0
  const toUnit = values.includes(to) && to !== fromUnit
    ? to : values.find(value => value !== fromUnit && (kind !== 'fuel' || value === 2)) ?? values.find(value => value !== fromUnit)
  return { kind, mode, fromUnit, toUnit, fromDate: '', toDate: '' }
}

export function bulkDefaultOffers(previous, current, accountUnit) {
  if (!previous || !current) return []
  const offers = []
  for (const kind of ['fuel', 'odometer']) {
    const field = kind === 'fuel' ? 'fuelUnit' : 'distanceUnit'
    const values = bulkUnitOptions(kind, 'relabel').map(option => option.value)
    const fallback = kind === 'odometer' ? (accountUnit === 1 ? 1 : 0) : null
    const from = previous[field] ?? fallback
    const to = current[field] ?? fallback
    if (from !== to && values.includes(from) && values.includes(to)) {
      const offer = { kind, from, to }
      if (kind === 'fuel' && (!VOLUME_UNITS.includes(from) || !VOLUME_UNITS.includes(to))) offer.mode = 'relabel'
      offers.push(offer)
    }
  }
  return offers
}

export function bulkSelectedCounts(rows, keys) {
  const selected = new Set(keys)
  return rows.reduce((counts, row) => {
    if (selected.has(row.key)) {
      if (row.kind === 'fillup') counts.fillupCount++
      if (row.kind === 'expense') counts.expenseCount++
    }
    return counts
  }, { fillupCount: 0, expenseCount: 0 })
}
