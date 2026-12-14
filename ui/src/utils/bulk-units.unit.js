import { bulkUnitOptions, initialBulkFilters, bulkDefaultOffers, bulkSelectedCounts } from './bulk-units'

it('uses only compatible liquid-volume and odometer units with different source and target', () => {
  expect(bulkUnitOptions('fuel').map(x => x.key)).toEqual(['litre', 'gallon', 'usgallon'])
  expect(bulkUnitOptions('odometer').map(x => x.key)).toEqual(['miles', 'kilometers'])
  expect(initialBulkFilters({ kind: 'odometer', from: '0', to: '1' })).toEqual({
    kind: 'odometer', mode: 'convert', fromUnit: 0, toUnit: 1, fromDate: '', toDate: '',
  })
  expect(initialBulkFilters({ kind: 'fuel', from: '2', to: '2' }).toUnit).not.toBe(2)
  expect(initialBulkFilters({ kind: 'fuel', from: '9', to: '9' })).toMatchObject({ fromUnit: 1, toUnit: 2 })
})

it('offers historical correction only for compatible changed defaults, with account fallback', () => {
  expect(bulkDefaultOffers({ fuelUnit: 1, distanceUnit: null }, { fuelUnit: 2, distanceUnit: 1 }, 0))
    .toEqual([{ kind: 'fuel', from: 1, to: 2 }, { kind: 'odometer', from: 0, to: 1 }])
  expect(bulkDefaultOffers({ fuelUnit: 3, distanceUnit: 1 }, { fuelUnit: 2, distanceUnit: null }, 1))
    .toEqual([{ kind: 'fuel', from: 3, to: 2, mode: 'relabel' }])
  expect(bulkUnitOptions('fuel', 'relabel').map(x => x.value)).toEqual([0, 1, 2, 3, 4, 5])
  expect(initialBulkFilters({ kind: 'fuel', mode: 'relabel', from: '4', to: '2' }))
    .toMatchObject({ mode: 'relabel', fromUnit: 4, toUnit: 2 })
  expect(bulkDefaultOffers(null, {}, 0)).toEqual([])
})

it('counts only explicitly selected preview records', () => {
  const rows = [{ key: 'fillup:1', kind: 'fillup' }, { key: 'expense:2', kind: 'expense' }, { key: 'fillup:3', kind: 'fillup' }]
  expect(bulkSelectedCounts(rows, ['fillup:1', 'expense:2'])).toEqual({ fillupCount: 1, expenseCount: 1 })
  expect(bulkSelectedCounts(rows, [])).toEqual({ fillupCount: 0, expenseCount: 0 })
})
