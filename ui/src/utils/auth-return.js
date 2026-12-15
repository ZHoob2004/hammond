// Redirects stay on this application's origin. Decode only to check
// dangerous path forms; preserve the original route/query encoding.
export function safeReturnPath(value) {
  if (typeof value !== 'string' || !value.startsWith('/') || value.length > 2048) return '/'
  try {
    const path = decodeURIComponent(value.split(/[?#]/, 1)[0])
    if (path.startsWith('//') || /[\\\r\n\t]/.test(value) || /[\\\r\n\t]/.test(path) ||
        path.startsWith('/api/') || ['/login', '/logout', '/initialize'].includes(path)) return '/'
    return value
  } catch (_) {
    return '/'
  }
}
