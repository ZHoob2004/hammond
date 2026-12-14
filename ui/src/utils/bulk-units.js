// Only volume units have compatible conversion targets; the other fuel
// unit enums denote different physical dimensions.
export const VOLUME_UNITS = [0, 1, 2]
const UNIT_KEYS = { fuel: ['litre', 'gallon', 'usgallon'], odometer: ['miles', 'kilometers'] }

export function bulkUnitOptions(kind) {
  return (UNIT_KEYS[kind] || []).map((key, value) => ({ key, value }))
}

export function initialBulkFilters(query = {}) {
  const kind = query.kind === 'odometer' ? 'odometer' : 'fuel'
  const values = bulkUnitOptions(kind).map(option => option.value)
  const from = query.from == null || query.from === '' ? NaN : Number(query.from)
  const to = query.to == null || query.to === '' ? NaN : Number(query.to)
  const fromUnit = values.includes(from) ? from : kind === 'fuel' ? 1 : 0
  const toUnit = values.includes(to) && to !== fromUnit
    ? to : values.find(value => value !== fromUnit && (kind !== 'fuel' || value === 2)) ?? values.find(value => value !== fromUnit)
  return { kind, mode: 'convert', fromUnit, toUnit, fromDate: '', toDate: '' }
}

export function bulkDefaultOffers(previous, current, accountUnit) {
  if (!previous || !current) return []
  const offers = []
  for (const kind of ['fuel', 'odometer']) {
    const field = kind === 'fuel' ? 'fuelUnit' : 'distanceUnit'
    const values = bulkUnitOptions(kind).map(option => option.value)
    const fallback = kind === 'odometer' ? (accountUnit === 1 ? 1 : 0) : null
    const from = previous[field] ?? fallback
    const to = current[field] ?? fallback
    if (from !== to && values.includes(from) && values.includes(to)) {
      offers.push({ kind, from, to })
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
