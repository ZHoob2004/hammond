// Both controls operate on the browser's local calendar and clock. Preserve
// the other part of the original instant when editing either independently.
export function replaceTransactionDay(current, day) {
  if (!(day instanceof Date) || !Number.isFinite(day.getTime())) return current
  const date = current instanceof Date && Number.isFinite(current.getTime()) ? new Date(current) : new Date()
  date.setFullYear(day.getFullYear(), day.getMonth(), day.getDate())
  return date
}

export function transactionTime(date) {
  if (!(date instanceof Date) || !Number.isFinite(date.getTime())) return ''
  return [date.getHours(), date.getMinutes(), date.getSeconds()].map(n => String(n).padStart(2, '0')).join(':')
}

export function replaceTransactionTime(current, time) {
  if (!(current instanceof Date) || !Number.isFinite(current.getTime())) return current
  if (!/^([01]\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$/.test(time)) return current
  const [hours, minutes, seconds = 0] = time.split(':').map(Number)
  if (hours === current.getHours() && minutes === current.getMinutes() && seconds === current.getSeconds()) return current
  const date = new Date(current)
  date.setHours(hours, minutes, seconds, 0)
  return date
}
