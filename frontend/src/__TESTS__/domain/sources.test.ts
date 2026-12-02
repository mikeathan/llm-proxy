import { describe, expect, it } from 'vitest'
import { blankSourceForm, bodyOf, childPath, formOf, labelOf, nameableKey, readLine } from '../../domain/sources'

describe('the source form', () => {
  it('sends each read, without values that have no path', () => {
    const f = {
      ...blankSourceForm(), name: ' jellyfin ', url: 'http://192.168.50.10:8096', auth_kind: 'bearer' as const,
      reads: [{ name: ' counts ', path: ' /Items/Counts ', about: '', fields: [{ label: 'Movies', path: ' MovieCount ', unit: '' }, { label: 'x', path: ' ' }] }],
    }
    expect(bodyOf(f)).toEqual({
      name: 'jellyfin', about: '', url: 'http://192.168.50.10:8096', auth_kind: 'bearer',
      reads: [{ name: 'counts', path: '/Items/Counts', fields: [{ label: 'Movies', path: 'MovieCount' }] }],
    })
    expect(bodyOf({ ...f, secret: 'k' }).secret).toBe('k')
  })

  it('sends the key only with a sign-in that uses one, and the header name only for a header', () => {
    const f = { ...blankSourceForm(), name: 'ha', url: 'http://ha', auth_header: 'X-Key', secret: 'k' }
    expect(bodyOf(f)).not.toHaveProperty('secret')
    expect(bodyOf(f)).not.toHaveProperty('auth_header')
    expect(bodyOf({ ...f, auth_kind: 'header' })).toMatchObject({ auth_header: 'X-Key', secret: 'k' })
  })

  it('edits a saved source with an empty key box', () => {
    const form = formOf({ name: 'ha', url: 'http://ha', host: 'ha', enabled: true, auth_kind: 'bearer', has_secret: true, reads: [{ name: 'a', path: '/a' }], tool: 'source__ha' })
    expect(form.secret).toBe('')
    expect(form.reads).toEqual([{ name: 'a', path: '/a', about: '', fields: [] }])
  })
})

describe('paths from the answer tree', () => {
  it('joins keys and positions', () => {
    expect(childPath('', 'MovieCount')).toBe('MovieCount')
    expect(childPath('data', 0)).toBe('data[0]')
    expect(childPath('data[0]', 'value')).toBe('data[0].value')
  })

  it('offers only keys the grammar can name', () => {
    expect(nameableKey('MovieCount')).toBe(true)
    expect(nameableKey('a.b')).toBe(false)
    expect(nameableKey('x[1]')).toBe(false)
    expect(nameableKey('')).toBe(false)
  })

  it('makes a label from the last key', () => {
    expect(labelOf('MovieCount')).toBe('Movie count')
    expect(labelOf('stats.ads_blocked_today')).toBe('Ads blocked today')
    expect(labelOf('data[0].values[0].value')).toBe('Value')
  })

  it('writes a read as one line', () => {
    expect(readLine({ name: 'counts', fields: [{ label: 'Movies', path: 'MovieCount' }] })).toBe('counts: Movies')
    expect(readLine({ name: 'playing', about: 'what is on now' })).toBe('playing: what is on now')
    expect(readLine({ name: 'raw' })).toBe('raw')
  })
})
