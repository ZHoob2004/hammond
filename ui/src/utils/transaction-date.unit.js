import { replaceTransactionDay, replaceTransactionTime, transactionTime } from './transaction-date'

const original = () => new Date(2024, 0, 15, 17, 30, 42, 123)

it('preserves the original time and milliseconds when changing the calendar date', () => {
  const initial = original()
  const changed = replaceTransactionDay(initial, new Date(2024, 1, 2))
  expect(changed).toEqual(new Date(2024, 1, 2, 17, 30, 42, 123))
  expect(initial).toEqual(original())
})

it('changes local time without changing the calendar day', () => {
  expect(replaceTransactionTime(original(), '08:09:10')).toEqual(new Date(2024, 0, 15, 8, 9, 10))
  expect(replaceTransactionTime(original(), '08:09')).toEqual(new Date(2024, 0, 15, 8, 9, 0))
  expect(transactionTime(original())).toBe('17:30:42')
  const initial = original()
  expect(replaceTransactionTime(initial, '17:30:42')).toBe(initial)
})

it('keeps the date when a control emits an invalid or empty value', () => {
  const initial = original()
  for (const value of ['', '24:00', '10:60', 'bad', null]) expect(replaceTransactionTime(initial, value)).toBe(initial)
  expect(replaceTransactionDay(initial, null)).toBe(initial)
  expect(replaceTransactionDay(initial, new Date('invalid'))).toBe(initial)
  expect(transactionTime(null)).toBe('')
  expect(transactionTime(new Date('invalid'))).toBe('')
  expect(replaceTransactionTime(null, '08:00')).toBe(null)
  expect(replaceTransactionDay(null, new Date(2024, 0, 1)).getDate()).toBe(1)
})
