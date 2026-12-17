import { describe, expect, it } from 'vitest'
import { blankForm, blankSourceForm, bodyOf, childPath, itemPath, formOf, formOfPreset, groupPresets, groupSources, labelOf, nameableKey, readLine, addCandidates } from '../../domain/sources'
import type { HttpSource, SourcePreset } from '../../types/panels'
import { certificateShaped, sourceProblems, stillNeeded } from '../../domain/sourceChecks'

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
    const ok = { ...blankSourceForm(), name: 'pt', url: 'https://x', cert_pem: PEM, reads: [{ name: 'a', from: '', path: '/a', about: '', method: 'GET' as const, body: '', fields: [] }] }
    expect(sourceProblems(ok, false)).toEqual([])
    expect(sourceProblems({ ...ok, cert_pem: 'hello' }, false).map((p) => p.field)).toEqual(['cert'])
  })
})

describe('the source form', () => {
  it('sends each read, without values that have no path', () => {
    const f = {
      ...blankSourceForm(), name: ' jellyfin ', url: 'http://192.168.50.10:8096', auth_kind: 'bearer' as const,
      reads: [{ name: ' counts ', from: '', path: ' /Items/Counts ', about: '', method: 'GET' as const, body: '', fields: [{ label: 'Movies', path: ' MovieCount ', unit: '' }, { label: 'x', path: ' ' }] }],
    }
    expect(bodyOf(f)).toEqual({
      name: 'jellyfin', about: '', url: 'http://192.168.50.10:8096', auth_kind: 'bearer', cert_pem: '',
      reads: [{ name: 'counts', path: '/Items/Counts', fields: [{ label: 'Movies', path: 'MovieCount' }] }],
    })
    expect(bodyOf({ ...f, secret: 'k' }).secret).toBe('k')
  })

  it('asks for a basic sign-in as user:password before Save, and says so in one line', () => {
    const f = { ...blankSourceForm(), name: 'router', url: 'http://192.168.1.1', auth_kind: 'basic' as const, reads: [{ name: 'a', from: '', path: '/x', about: '', method: 'GET' as const, body: '', fields: [] }] }
    const problem = (secret: string) => sourceProblems({ ...f, secret }, true).find((p) => p.field === 'secret')?.text
    expect(problem('')).toContain('Type the key')
    expect(problem('admin')).toContain('colon')
    expect(problem(':pw')).toContain('colon')
    expect(problem('admin:p:w')).toBeUndefined()
    expect(problem('admin:')).toBeUndefined()
    expect(stillNeeded(sourceProblems({ ...f, secret: '' }, true))).toBe('Still needed: the user and password.')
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
    expect(form.reads).toEqual([{ name: 'a', from: '', path: '/a', about: '', method: 'GET' as const, body: '', fields: [] }])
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

  it('names an item of a list of named records by its name, so a pick survives the list changing order (ADR-0149)', () => {
    const states = [{ n: 'standby', vb: false }, { n: 'fanspeed', v: 37 }]
    expect(itemPath('states', states, 1)).toBe('states[n=fanspeed]')
    expect(itemPath('d', [{ name: 'pm2.5' }], 0)).toBe('d[name=pm2.5]')
  })

  it('keeps the position when no name is there to use: plain values, a name used twice, a name the path cannot hold', () => {
    expect(itemPath('xs', [1, 2], 1)).toBe('xs[1]')
    expect(itemPath('xs', [{ n: 'a' }, { n: 'a' }], 1)).toBe('xs[1]')
    expect(itemPath('xs', [{ n: 'a]b' }], 0)).toBe('xs[0]')
    expect(itemPath('xs', [{ n: ' a' }], 0)).toBe('xs[0]')
    expect(itemPath('xs', [{ value: 1 }], 0)).toBe('xs[0]')
    // A feed's items each have an id: a pick of the first one must stay the first one, not freeze on one record.
    expect(itemPath('activities', [{ id: 987654, distance: 5 }, { id: 987653, distance: 3 }], 0)).toBe('activities[0]')
  })

  it('labels a value of a named item by the item\'s name when the last key says little', () => {
    expect(labelOf('states[n=fanspeed].v')).toBe('Fanspeed')
    expect(labelOf('rooms[name=Living room].temperature')).toBe('Temperature')
    expect(labelOf('states[n=filter_usage]')).toBe('Filter usage')
  })

  it('writes a read as one line', () => {
    expect(readLine({ name: 'counts', fields: [{ label: 'Movies', path: 'MovieCount' }] })).toBe('counts: Movies')
    expect(readLine({ name: 'playing', about: 'what is on now' })).toBe('playing: what is on now')
    expect(readLine({ name: 'raw' })).toBe('raw')
  })
})

describe('addCandidates', () => {
  const read = (name: string, path: string) => ({ name, from: '', path, about: '', method: 'GET' as const, body: '', fields: [] })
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

describe('a POST read, a key in the address and the live checks of the Tier A handoff', () => {
  const read = { name: 'series', from: '', path: '/graphql', about: '', method: 'POST' as const, body: ' {"query":"{ series { title } }"} ', fields: [] }

  it('sends a POST read with its trimmed body, and a read switched back to GET keeps no body', () => {
    const f = { ...blankSourceForm(), name: 'sonarr', url: 'http://192.168.50.10:8989', reads: [read, { ...read, name: 'plain', method: 'GET' as const }] }
    const sent = bodyOf(f).reads!
    expect(sent[0]).toMatchObject({ method: 'POST', body: '{"query":"{ series { title } }"}' })
    expect(sent[1]).not.toHaveProperty('method')
    expect(sent[1]).not.toHaveProperty('body')
  })

  it('brings the method and body back into the form, and a draft that has none is a GET', () => {
    const form = formOf({ name: 's', url: 'http://x', host: 'x', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__s', reads: [{ name: 'a', path: '/a', method: 'POST', body: '{}' }, { name: 'b', path: '/b' }] })
    expect(form.reads.map((r) => [r.method, r.body])).toEqual([['POST', '{}'], ['GET', '']])
  })

  it('needs a JSON body for a POST read, said beside the read, and none for a GET', () => {
    const base = { ...blankSourceForm(), name: 's', url: 'http://x' }
    expect(sourceProblems({ ...base, reads: [{ ...read, body: '' }] }, false).map((p) => p.field)).toEqual(['read-body'])
    expect(sourceProblems({ ...base, reads: [{ ...read, body: 'query { x' }] }, false).map((p) => p.field)).toEqual(['read-body'])
    expect(sourceProblems({ ...base, reads: [{ ...read, body: '"text"' }] }, false).map((p) => p.field)).toEqual(['read-body'])
    expect(sourceProblems({ ...base, reads: [read] }, false)).toEqual([])
  })

  it('sends the parameter name of a key in the address, and asks for it, in a valid shape, before Save', () => {
    const f = { ...blankSourceForm(), name: 'plex', url: 'http://192.168.50.10:32400', auth_kind: 'query' as const, auth_header: ' X-Plex-Token ', secret: 'k', reads: [{ name: 'status', from: '', path: '/status?details=1', about: '', method: 'GET' as const, body: '', fields: [] }] }
    expect(bodyOf(f)).toMatchObject({ auth_kind: 'query', auth_header: 'X-Plex-Token', secret: 'k' })
    expect(sourceProblems(f, true)).toEqual([])
    expect(sourceProblems({ ...f, auth_header: '' }, true).map((p) => p.field)).toEqual(['header'])
    expect(sourceProblems({ ...f, auth_header: '1st' }, true).map((p) => p.field)).toEqual(['header'])
  })

  it('refuses a read that already names the parameter the key goes in', () => {
    const f = { ...blankSourceForm(), name: 'plex', url: 'http://x', auth_kind: 'query' as const, auth_header: 'X-Plex-Token', secret: 'k', reads: [{ name: 'status', from: '', path: '/status?x-plex-token=abc', about: '', method: 'GET' as const, body: '', fields: [] }] }
    const problems = sourceProblems(f, true)
    expect(problems.map((p) => p.field)).toEqual(['read-path'])
    expect(problems[0]!.text).toContain('take it out of the path')
  })

  // Live check 17: "list all movies in jellyfin" with no read for movies. The card the assistant draws is a change to the saved source; the form
  // opens with the old read, the new one and the same sign-in, and with no key typed.
  it('opens a drafted movies read beside the saved reads with the same sign-in and no key typed', () => {
    const path = '/Items?IncludeItemTypes=Movie&Recursive=true&SortBy=SortName&EnableImages=false&EnableUserData=false'
    const draft = { name: 'jellyfin', url: 'http://192.168.50.10:8096', host: '192.168.50.10:8096', auth_kind: 'header' as const, auth_header: 'X-Emby-Token', changes: true,
      reads: [{ name: 'counts', path: '/Items/Counts' }, { name: 'movies', path, fields: [{ label: 'Title', path: 'Items[*].Name' }] }] }
    const form = formOf(draft)
    expect(form.reads.map((r) => r.name)).toEqual(['counts', 'movies'])
    expect(form.reads[1]!.path).toBe(path)
    expect([form.auth_kind, form.auth_header, form.secret]).toEqual(['header', 'X-Emby-Token', ''])
    expect(sourceProblems(form, false)).toEqual([])
    expect(bodyOf(form)).not.toHaveProperty('secret')
    expect(bodyOf(form).reads![1]!.fields).toEqual([{ label: 'Title', path: 'Items[*].Name' }])
  })

  // Live check 10 (example 32): a source on the GitHub API with one read per repository and the value tag_name.
  it('saves a source with one read per repository and the value tag_name', () => {
    const repos = ['jellyfin/jellyfin', 'immich-app/immich'].map((r) => ({ name: r.split('/')[1]!, from: '', path: `/repos/${r}/releases/latest`, about: '', method: 'GET' as const, body: '', fields: [{ label: 'Version', path: 'tag_name' }] }))
    const f = { ...blankSourceForm(), name: 'github', url: 'https://api.github.com', reads: repos }
    expect(sourceProblems(f, false)).toEqual([])
    expect(bodyOf(f).reads!.map((r) => [r.path, r.fields![0]!.path])).toEqual([['/repos/jellyfin/jellyfin/releases/latest', 'tag_name'], ['/repos/immich-app/immich/releases/latest', 'tag_name']])
  })
})

describe('a known service (ADR-0146)', () => {
  const garmin: SourcePreset = {
    id: 'garmin', title: 'Garmin Connect', about: 'Health data', key_help: 'Make a key', key_url: 'https://connect.garmin.com/app/settings/personalApiToken',
    entry: {
      name: 'garmin', url: 'https://personal.connectapi.garmin.com', host: 'personal.connectapi.garmin.com', enabled: true, auth_kind: 'exchange',
      token_path: '/personalapitoken-service/personal-api/personal-api-key/token', token_scheme: 'ApiKey', has_secret: false, every: 900, panels_only: true,
      reads: [{ name: 'today', path: '/usersummary-service/v2/dailysummaries?startDate={date:today}&endDate={date:today}' }], tool: 'source__garmin',
    },
  }

  it('fills a new form and sends the exchange sign-in, the floor and the chat switch', () => {
    const f = { ...formOfPreset(garmin), secret: 'k' }
    expect(f.preset).toBe('garmin')
    expect(blankForm(f)).toBe(false)
    expect(blankForm(blankSourceForm())).toBe(true)
    const body = bodyOf(f)
    expect(body).toMatchObject({ auth_kind: 'exchange', token_path: garmin.entry.token_path, token_scheme: 'ApiKey', every: 900, panels_only: true, secret: 'k' })
    expect(body).not.toHaveProperty('preset')
    expect(sourceProblems(f, true)).toEqual([])
  })

  it('needs a token path and a scheme for the exchange sign-in', () => {
    const f = { ...formOfPreset(garmin), secret: 'k' }
    expect(sourceProblems({ ...f, token_path: '' }, true).map((p) => p.field)).toEqual(['token'])
    expect(sourceProblems({ ...f, token_path: '/t?key=x' }, true).map((p) => p.field)).toEqual(['token'])
    expect(sourceProblems({ ...f, token_scheme: 'Api Key' }, true).map((p) => p.field)).toEqual(['token'])
    expect(bodyOf({ ...f, auth_kind: 'bearer' })).not.toHaveProperty('token_path')
  })
})

describe('categories', () => {
  const src = (name: string, category?: HttpSource['category']): HttpSource =>
    ({ name, url: `http://${name}`, host: name, enabled: true, auth_kind: 'none', has_secret: false, reads: [], tool: `source__${name}`, ...(category ? { category } : {}) })

  it('groups sources in the fixed order, with no category or an unknown one under Other, and leaves empty groups out', () => {
    const groups = groupSources([src('pihole', 'network'), src('misc'), src('garmin', 'health'), src('odd', 'sports' as HttpSource['category']), src('jellyfin', 'media')])
    expect(groups.map((g) => [g.id, g.items.map((s) => s.name)])).toEqual([
      ['health', ['garmin']], ['media', ['jellyfin']], ['network', ['pihole']], ['other', ['misc', 'odd']],
    ])
    expect(groups[0]!.label).toBe('Health & fitness')
  })

  it('groups the known services the same way', () => {
    const preset = (id: string, category?: HttpSource['category']): SourcePreset =>
      ({ id, title: id, about: '', key_help: '', key_url: '', entry: src(id, category) })
    expect(groupPresets([preset('plex', 'media'), preset('garmin', 'health')]).map((g) => g.id)).toEqual(['health', 'media'])
  })

  it('keeps a category from the saved source to the form and back, and sends none while unset', () => {
    expect(formOf(src('garmin', 'health')).category).toBe('health')
    expect(bodyOf(formOf(src('garmin', 'health'))).category).toBe('health')
    expect(bodyOf(blankSourceForm())).not.toHaveProperty('category')
  })
})

describe('a source that signs in with steps (ADR-0149)', () => {
  const signIn = {
    secrets: ['email', 'password'],
    steps: [{ name: 'login', method: 'POST' as const, url: 'https://accounts.example.com/login', body: 'form' as const, fields: [{ name: 'u', value: '{secret:email}' }], results: [{ name: 'tok', path: 'token' }] }],
    send: [{ name: 'Authorization', value: 'Bearer {step:tok}' }],
  }
  const saved: HttpSource = { name: 'air', url: 'https://api.example.com', host: 'api.example.com', enabled: true, auth_kind: 'steps', has_secret: true, sign_in: signIn, reads: [{ name: 'a', path: '/a' }], tool: 'source__air' }

  it('edits a copy of the steps, and starts with no secret typed', () => {
    const f = formOf(saved)
    expect(f.sign_in).toEqual(signIn)
    f.sign_in!.steps[0]!.fields![0]!.value = 'changed'
    expect(signIn.steps[0]!.fields[0]!.value).toBe('{secret:email}')
    expect(f.secrets).toEqual({})
  })

  it('sends the steps, and the secrets only once any is typed', () => {
    const f = formOf(saved)
    expect(bodyOf(f)).toMatchObject({ auth_kind: 'steps', sign_in: signIn })
    expect(bodyOf(f)).not.toHaveProperty('secrets')
    expect(bodyOf({ ...f, secrets: { email: 'me@example.com', password: '' } }).secrets).toEqual({ email: 'me@example.com', password: '' })
    expect(bodyOf({ ...f, auth_kind: 'bearer', secret: 'k' })).not.toHaveProperty('sign_in')
    expect(bodyOf({ ...f, secrets: { email: 'a@b.c', password: 'pw', pin: 'stale' } }).secrets).toEqual({ email: 'a@b.c', password: 'pw' })
  })

  it('a steps form needs every secret typed when they are required, and complete steps', () => {
    const f = { ...formOf(saved), secrets: { email: 'me@example.com' } }
    expect(sourceProblems(f, true).map((p) => p.field)).toContain('secret')
    expect(sourceProblems(f, false).map((p) => p.field)).toContain('secret')
    expect(sourceProblems({ ...f, secrets: {} }, false).map((p) => p.field)).not.toContain('secret')
    const broken = { ...f, sign_in: { ...signIn, send: [] } }
    expect(sourceProblems(broken, false).map((p) => p.field)).toContain('steps')
  })
})
