import ImportGeneric from './import-generic.vue'

jest.mock('axios', () => ({ post: jest.fn() }))

const methods = ImportGeneric.methods

function create(rows, fullTank = false) {
  const vm = {
    fileData: rows, fileHeadings: rows[0], isFullTankString: fullTank,
    filledValueString: 'Full', notFilledValueString: 'Partial', invertFullTank: false,
    fileHeadingMap: { date: 0, odoReading: 1, fuelQuantity: 2, perUnitPrice: 3, totalAmount: -1, isTankFull: 4, comments: [5] },
  }
  vm.getUsedHeadings = methods.getUsedHeadings.bind(vm)
  return vm
}

it('maps CSV columns, calculates totals, preserves dates and composes comments', () => {
  const vm = create([
    ['Date','Odo','Qty','Price','Full','Note'],
    ['2024-01-15T08:00:00Z', 10000, 10, 3.5, true, 'Synthetic'],
  ])
  expect(methods.csvToJson.call(vm)).toEqual([{
    date: '2024-01-15T08:00:00.000Z', odoReading: 10000, fuelQuantity: 10,
    perUnitPrice: 3.5, totalAmount: 35, isTankFull: true, comments: 'Note: Synthetic\n',
  }])
})

it('maps full and partial string values case-insensitively', () => {
  const vm = create([
    ['Date','Odo','Qty','Price','Full','Note'],
    ['2024-01-15T08:00:00Z',10000,10,3.5,'FULL','First'],
    ['2024-01-16T08:00:00Z',10100,5,3.5,'Partial','Second'],
  ], true)
  expect(methods.csvToJson.call(vm).map(row => row.isTankFull)).toEqual([true, false])
  methods.clearHeadingProperty.call(vm, 'comments')
  expect(vm.fileHeadingMap.comments).toEqual([])
  methods.clearHeadingProperty.call(vm, 'totalAmount')
  expect(methods.getUsedHeadings.call(vm)).not.toContain('totalAmount')
})
