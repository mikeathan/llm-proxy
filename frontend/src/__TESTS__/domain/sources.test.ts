import { describe, expect, it } from 'vitest'
import { blankSourceForm, bodyOf, childPath, formOf, labelOf, nameableKey, readLine, addCandidates } from '../../domain/sources'
import { certificateShaped, sourceProblems } from '../../domain/sourceChecks'

const PEM = '-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----'

describe('a source certificate', () => {
  it('is sent with an https address, always (empty removes it), and never with plain http', () => {
    const f = { ...blankSourceForm(), name: 'pt', url: 'https://192.168.50.10:9443', cert_pem: ` ${PEM}\n ` }
    expect(bodyOf(f).cert_pem).toBe(PEM)
    expect(bodyOf({ ...f, cert_pem: '' })).toHaveProperty('cert_pem', '')
    expect(bodyOf({ ...f, url: 'http://192.168.50.10:9000' }).cert_pem).toBe('')
  })

  it('comes back into the form with who it names, and is checked for shape before Save', () => {
    const info = { pem: PEM, subject: 'portainer', issuer: 'portainer', expires: '2030-04-14T15:00:18Z', fingerprint: 'AA:BB' }
    const form = formOf({ name: 'pt', url: 'https://x', host: 'x', enabled: true, auth_kind: 'none', has_secret: false, reads: [{ name: 'a', path: '/a' }], tool: 'source__pt', cert_pem: PEM, certificate: info })
    expect(form.cert_pem).toBe(PEM)
    expect(form.cert_info).toEqual(info)
    expect(certificateShaped(PEM)).toBe(true)
    expect(certificateShaped(`${PEM}\n-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----`)).toBe(false)
    expect(certificateShaped('hello')).toBe(false)
    const ok = { ...blankSourceForm(), name: 'pt', url: 'https://x', cert_pem: PEM, reads: [{ name: 'a', from: '', path: '/a', about: '', fields: [] }] }
    expect(sourceProblems(ok, false)).toEqual([])
    expect(sourceProblems({ ...ok, cert_pem: 'hello' }, false).map((p) => p.field)).toEqual(['cert'])
  })
})

describe('the source form', () => {
  it('sends each read, without values that have no path', () => {
    const f = {
      ...blankSourceForm(), name: ' jellyfin ', url: 'http://192.168.50.10:8096', auth_kind: 'bearer' as const,
      reads: [{ name: ' counts ', from: '', path: ' /Items/Counts ', about: '', fields: [{ label: 'Movies', path: ' MovieCount ', unit: '' }, { label: 'x', path: ' ' }] }],
    }
    expect(bodyOf(f)).toEqual({
      name: 'jellyfin', about: '', url: 'http://192.168.50.10:8096', auth_kind: 'bearer', cert_pem: '',
      reads: [{ name: 'counts', path: '/Items/Counts', fields: [{ label: 'Movies', path: 'MovieCount' }] }],
    })
    expect(bodyOf({ ...f, secret: 'k' }).secret).toBe('k')
  })

  it('asks for a basic sign-in as user:password before Save, and says so in one line', () => {
    const f = { ...blankSourceForm(), name: 'router', url: 'http://192.168.1.1', auth_kind: 'basic' as const, reads: [{ name: 'a', from: '', path: '/x', about: '', fields: [] }] }
    const problem = (secret: string) => sourceProblems({ ...f, secret }, true).find((p) => p.field === 'secret')?.text
    expect(problem('')).toContain('Type the key')
    expect(problem('admin')).toContain('colon')
    expect(problem(':pw')).toContain('colon')
    expect(problem('admin:p:w')).toBeUndefined()
    expect(problem('admin:')).toBeUndefined()
  })

  it('sends the key only with a sign-in that uses one, and the header name only for a header', () => {
    const f = { ...blankSourceForm(), name: 'ha', url: 'http://ha', auth_header: 'X-Key', secret: 'k' }
    expect(bodyOf(f)).not.toHaveProperty('secret')
    expect(bodyOf(f)).not.toHaveProperty('auth_header')
    expect(bodyOf({ ...f, auth_kind: 'header' })).toMatchObject({ auth_header: 'X-Key', secret: 'k' })
  })

  it('keeps a unit from the saved source to the form and back to the body', () => {
    const src = { name: 'jf', url: 'http://jf', host: 'jf', enabled: true, auth_kind: 'none' as const, has_secret: false, tool: 'source__jf',
      reads: [{ name: 'movies', path: '/m', fields: [{ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: 'ticks' }, { label: 'Title', path: 'Items[*].Name' }] }] }
    const form = formOf(src)
    const [first] = form.reads
    expect(first?.fields.map((f) => f.unit)).toEqual(['ticks', undefined])
    expect(bodyOf(form).reads?.map((r) => r.fields)[0]).toEqual([{ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: 'ticks' }, { label: 'Title', path: 'Items[*].Name' }])
  })

  it('edits a saved source with an empty key box', () => {
    const form = formOf({ name: 'ha', url: 'http://ha', host: 'ha', enabled: true, auth_kind: 'bearer', has_secret: true, reads: [{ name: 'a', path: '/a' }], tool: 'source__ha' })
    expect(form.secret).toBe('')
    expect(form.reads).toEqual([{ name: 'a', from: '', path: '/a', about: '', fields: [] }])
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

describe('addCandidates', () => {
  const read = (name: string, path: string) => ({ name, from: '', path, about: '', fields: [] })
  it('replaces the blank read, skips a path already there, numbers a taken name, and stays within the bound', () => {
    const got = addCandidates([read('main', '')], [{ path: '/a/counts', name: 'counts' }, { path: '/b/counts', name: 'counts', about: 'B' }], 16)
    expect(got.map((r) => r.name)).toEqual(['counts', 'counts-2'])
    expect(got[1]!.about).toBe('B')
    const again = addCandidates(got, [{ path: '/a/counts', name: 'x' }], 16)
    expect(again).toHaveLength(2)
    expect(addCandidates([read('a', '/a')], [{ path: '/b', name: 'b' }, { path: '/c', name: 'c' }], 2).map((r) => r.path)).toEqual(['/a', '/b'])
  })
  it('keeps the form as it was when nothing could be added', () => {
    const blank = [read('main', '')]
    expect(addCandidates(blank, [], 16)).toBe(blank)
  })
})
