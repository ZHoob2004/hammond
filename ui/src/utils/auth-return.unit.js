import { safeReturnPath } from './auth-return'

it('permits only safe local routes', () => {
  expect(safeReturnPath('/settings?example=1')).toBe('/settings?example=1')
  for (const value of [null, {}, 'https://evil.test', '//evil.test', '/%2fevil.test',
    '/\\evil.test', '/%5cevil.test', '/api/auth/browser/login', '/logout', '/login', '/initialize', '/%']) {
    expect(safeReturnPath(value)).toBe('/')
  }
})
