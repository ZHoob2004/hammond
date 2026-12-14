import Fillup from './createFillup.vue'
import Expense from './createExpense.vue'

jest.mock('@state/store', () => ({ __esModule: true, default: { dispatch: jest.fn(), state: { auth: {} } } }))
jest.mock('axios', () => ({ get: jest.fn(), post: jest.fn(), put: jest.fn() }))

it.each([[Fillup, 'fillupModel'], [Expense, 'expenseModel']])('preserves timestamps in the form controls', (view, key) => {
  const original = new Date(2024, 0, 15, 14, 31, 25, 321)
  const vm = { [key]: { date: original } }
  expect(view.computed.entryDate.get.call(vm)).toEqual(original)
  expect(view.computed.entryDate.get.call(vm)).not.toBe(original)
  expect(view.computed.entryTime.get.call(vm)).toBe('14:31:25')
  view.computed.entryDate.set.call(vm, new Date(2024, 0, 16))
  expect(vm[key].date).toEqual(new Date(2024, 0, 16, 14, 31, 25, 321))
  view.computed.entryTime.set.call(vm, '15:45:10')
  expect(vm[key].date).toEqual(new Date(2024, 0, 16, 15, 45, 10))
  expect(original.getDate()).toBe(15)
  vm[key].date = null
  expect(view.computed.entryDate.get.call(vm)).toBeNull()
})
