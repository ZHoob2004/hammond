import { decimalEntryText, decimalEntryError, parseDecimalEntry, MAX_FLOAT32 } from './numeric-entry'

describe('numeric entry', () => {
  it.each([
    ['0', 0], ['0012', 12], ['12.3456', 12.3456], ['12,3456', 12.3456],
    ['.25', 0.25], [',25', 0.25], ['12.', 12], ['12,', 12],
  ])('parses a complete decimal without rounding: %s', (text, expected) => {
    expect(parseDecimalEntry(text)).toBe(expected)
  })

  it.each(['', '.', ',', '1,234.56', '1.234,56', '1,2,3', '1e4', '-1', '1 234', '12abc',
    'Infinity', 'NaN', ' 12 ', '9'.repeat(40), '0.' + '0'.repeat(50) + '1',
  ])('rejects malformed or unrepresentable values: %s', text => {
    expect(parseDecimalEntry(text)).toBeNull()
  })

  it('formats numeric API values without grouping or exponents', () => {
    expect(decimalEntryText(null)).toBe('')
    expect(decimalEntryText('')).toBe('')
    expect(decimalEntryText(0)).toBe('0')
    expect(decimalEntryText(1234.123456)).toBe('1234.123456')
    expect(decimalEntryText(0.00000001)).toBe('0.00000001')
    expect(decimalEntryText(MAX_FLOAT32)).not.toMatch(/[eE,]/)
    expect(decimalEntryText('2,3')).toBe('2,3')
  })

  it('distinguishes required positive values from zero-allowed fields', () => {
    expect(decimalEntryError('', true)).toBe('')
    expect(decimalEntryError('0', true)).toBe('positive')
    expect(decimalEntryError('0', false)).toBe('')
    expect(decimalEntryError('4,25', true)).toBe('')
    expect(decimalEntryError('abc', false)).toBe('nonnegative')
    expect(decimalEntryError('abc', true)).toBe('positive')
  })
})
