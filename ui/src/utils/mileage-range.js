import { addDays, addMonths, endOfDay, startOfDay, startOfMonth, startOfWeek, startOfYear } from 'date-fns'

// Date filters use the user's local calendar, not the time of day at which
// the filter is selected. Keep the existing all-time API query sentinel.
export function mileageStartDate(option, now = new Date()) {
  switch (option) {
    case 'this_week': return startOfWeek(now, { weekStartsOn: 1 })
    case 'this_month': return startOfMonth(now)
    case 'past_30_days': return startOfDay(addDays(now, -30))
    case 'past_3_months': return startOfDay(addMonths(now, -3))
    case 'this_year': return startOfYear(now)
    default: return new Date(1969, 4, 20)
  }
}

export function mileageTimeBounds(rows, { since, allTime = false, fillups = [], now = new Date() }) {
  const max = endOfDay(now).getTime()
  let min = startOfDay(since).getTime()
  if (allTime) {
    // The first fillup establishes the history start even though it has no
    // fuel economy observation. Never use the historical query sentinel as
    // the display boundary. Ignore malformed or future-dated records.
    min = Infinity
    for (const row of [...fillups, ...rows]) {
      const timestamp = new Date(row.date).getTime()
      if (row.date != null && Number.isFinite(timestamp) && timestamp <= max) {
        min = Math.min(min, startOfDay(timestamp).getTime())
      }
    }
  }
  if (!Number.isFinite(min) || min >= max) min = startOfDay(now).getTime()
  return { min, max }
}
