// Accept the decimal key produced by both dot- and comma-based keyboards.
// No grouping separators, exponents, or partial parseFloat results.
export const MAX_FLOAT32 = 3.4028234663852886e38
export function parseDecimalEntry(value) {
  const raw = String(value == null ? '' : value)
  if (!/^(?:[0-9]+(?:[.,][0-9]*)?|[.,][0-9]+)$/.test(raw)) return null
  const number = Number(raw.replace(',', '.'))
  return Number.isFinite(number) && number <= MAX_FLOAT32 && (number === 0 || Math.fround(number) > 0) ? number : null
}

export function decimalEntryText(value) {
  if (value == null || value === '') return ''
  return typeof value === 'number'
    ? value.toLocaleString('en-US', { useGrouping: false, maximumSignificantDigits: 21 })
    : String(value)
}

export function decimalEntryError(raw, positive) {
  if (raw === '') return ''
  const value = parseDecimalEntry(raw)
  return value === null || (positive && value === 0) ? (positive ? 'positive' : 'nonnegative') : ''
}
