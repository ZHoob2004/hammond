import { mileageStartDate, mileageTimeBounds } from './mileage-range'

it.each([
  ['this_week', new Date(2026, 11, 14)],
  ['this_month', new Date(2026, 11, 1)],
  ['past_30_days', new Date(2026, 10, 14)],
  ['past_3_months', new Date(2026, 8, 14)],
  ['this_year', new Date(2026, 0, 1)],
  ['all_time', new Date(1969, 4, 20)],
])('uses the local midnight for %s', (option, expected) => {
  expect(mileageStartDate(option, new Date(2026, 11, 14, 14, 30, 22))).toEqual(expected)
})

it('handles Sundays and month-end and year boundaries', () => {
  expect(mileageStartDate('this_week', new Date(2026, 11, 13, 18))).toEqual(new Date(2026, 11, 7))
  expect(mileageStartDate('past_3_months', new Date(2024, 4, 31, 18))).toEqual(new Date(2024, 1, 29))
  expect(mileageStartDate('past_30_days', new Date(2026, 0, 1, 18))).toEqual(new Date(2025, 11, 2))
})

it('gives every finite period an end-of-today bound, including a one-day range', () => {
  const now = new Date(2026, 11, 14, 14, 30)
  for (const option of ['this_week','this_month','past_30_days','past_3_months','this_year']) {
    const since = mileageStartDate(option, now)
    expect(mileageTimeBounds([], { since, now })).toEqual({
      min: since.getTime(), max: new Date(2026, 11, 14, 23, 59, 59, 999).getTime(),
    })
  }
})

it('uses the earliest real record and ignores malformed and future records', () => {
  const now = new Date(2026, 11, 14, 14, 30)
  const since = mileageStartDate('all_time', now)
  const fillups = [{date:null}, {date:'bad'}, {date:new Date(2026,11,15)}, {date:new Date(2022,5,7,10)}]
  const rows = [{date:new Date(2024,0,1,12)}]
  const max = new Date(2026,11,14,23,59,59,999).getTime()
  expect(mileageTimeBounds(rows,{since,allTime:true,fillups,now})).toEqual({min:new Date(2022,5,7).getTime(),max})
  expect(mileageTimeBounds([], {since,allTime:true,fillups:fillups.slice(0,3),now})).toEqual({min:new Date(2026,11,14).getTime(),max})
  expect(mileageTimeBounds(rows,{since,allTime:true,now}).min).toBe(new Date(2024,0,1).getTime())
  expect(mileageTimeBounds([], {since:new Date('invalid'),now}).min).toBe(new Date(2026,11,14).getTime())
})
