import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { ref } from 'vue'
import SourceDetail from '../../../components/agents/SourceDetail.vue'
import { blankSourceForm, formOf } from '../../../domain/sources'
import { SOURCE_SECRET_HOST_CHANGED } from '../../../constants/panels'
import type { HttpSource, SourceForm as Form, SourcePreset, SourceTestAnswer } from '../../../types/panels'

const net = vi.hoisted(() => ({ devices: vi.fn(async () => ({ devices: [] as unknown[] })), nearby: vi.fn(async () => ({ enabled: false, running: false, devices: [] })), nearbyLook: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: net }))
const sourcesApi = vi.hoisted(() => ({ discover: vi.fn(async () => ({ ok: false, problem: 'nothing' })) }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: sourcesApi }))
vi.mock('../../../services/agents/housekeepingService', () => ({
  ChangesService: { list: vi.fn(async () => ({ changes: [] })), undo: vi.fn() },
  IdleService: { list: vi.fn(async () => ({ items: [], idle_after_days: 30 })), keep: vi.fn() },
  WatchesService: { list: vi.fn(async () => ({ enabled: true, watches: [], channels: [], max: 20 })), add: vi.fn(), remove: vi.fn() },
}))

const saved = (over: Partial<HttpSource> = {}): HttpSource => ({
  name: 'jellyfin', url: 'http://192.168.50.10:8096', host: '192.168.50.10:8096', enabled: true, auth_kind: 'header', auth_header: 'Authorization',
  has_secret: true, reads: [{ name: 'counts', from: '', path: '/Items/Counts' }], tool: 'source__jellyfin', ...over,
})

// A parent that keeps the form, as the page does, so typing is reflected back.
function mountDetail(props: { form?: Partial<Form>; current?: HttpSource; dirty?: boolean; test?: SourceTestAnswer | null; testedRead?: string; presets?: SourcePreset[] } = {}) {
  const model = ref<Form>({ ...(props.current ? formOf(props.current) : blankSourceForm()), ...props.form })
  const w = mount(SourceDetail, {
    props: {
      modelValue: model.value, current: props.current, dirty: props.dirty ?? false, saving: false, testing: false, testingRead: '',
      results: props.test && props.testedRead ? { [props.testedRead]: props.test } : {}, testedRead: props.testedRead ?? '', error: '', presets: props.presets,
      'onUpdate:modelValue': (f: Form) => { model.value = f; void w.setProps({ modelValue: f }) },
    },
    global: { stubs: { Icon: true, RouterLink: RouterLinkStub } },
  })
  return { w, model }
}

describe('SourceDetail', () => {
  it('signs in with a user and password: its own label, a user:password box and a hint', async () => {
    const { w } = mountDetail({ form: { auth_kind: 'basic' } })
    const labels = w.get('[data-test="source-connection"]').text()
    expect(labels).toContain('User and password')
    expect(labels).toContain('Type it as user:password.')
    expect(w.get('[data-test="source-secret"]').attributes('placeholder')).toBe('user:password')
    expect(w.find('[data-test="source-header"]').exists()).toBe(false)
  })

  it('starts a new source from a service found on the network: the address, a name and the category are filled, and its endpoints are looked for', async () => {
    net.devices.mockResolvedValueOnce({ devices: [{ mac: 'aa', ip: '192.168.50.20', name: 'Air filter', open_ports: [80], first_seen: '', last_seen: '', approved: true, randomized: false, new: false }] })
    const { w, model } = mountDetail()
    await flushPromises()
    await w.get('[data-test="source-found-use"]').trigger('click')
    await flushPromises()
    expect(model.value).toMatchObject({ url: 'http://192.168.50.20', name: 'air-filter', category: 'other' })
    expect(w.find('[data-test="source-presets"]').exists()).toBe(false)
    expect(w.find('[data-test="source-discover-panel"]').exists()).toBe(true)
    expect(sourcesApi.discover).toHaveBeenCalledWith(expect.objectContaining({ url: 'http://192.168.50.20' }))
  })

  it('opens a new source with no read, and a read is added by the owner', async () => {
    const { w } = mountDetail()
    await w.get('[data-test="source-any"]').trigger('click')
    expect(w.find('[data-test="source-read"]').exists()).toBe(false)
    expect(w.get('[data-test="source-reads-empty"]').text()).toContain('No reads yet')
    await w.get('[data-test="source-read-add"]').trigger('click')
    expect(w.findAll('[data-test="source-read-tab"]')).toHaveLength(1)
    expect(w.findAll('[data-test="source-read"]')).toHaveLength(1)
  })

  it('says what is missing, marks each empty field when Save is pressed, and saves nothing', async () => {
    const { w } = mountDetail({ form: { auth_kind: 'header', reads: [{ name: 'a', from: '', path: '', about: '', method: 'GET' as const, body: '', fields: [] }] } })
    expect(w.get('[data-test="source-needed"]').text()).toBe('Still needed: a name, an address, the header name, the key, a read path.')
    expect(w.get('[data-test="source-needed"]').classes()).not.toContain('text-state-error')
    expect(w.get('[data-test="source-name"]').attributes('aria-invalid')).toBeUndefined()
    await w.get('[data-test="source-form"]').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    for (const id of ['source-name', 'source-url', 'source-header', 'source-secret', 'source-read-path']) {
      expect(w.get(`[data-test="${id}"]`).attributes('aria-invalid'), id).toBe('true')
    }
    expect(w.get('[data-test="source-needed"]').classes()).toContain('text-state-error')
    expect(w.text()).toContain('Name the header the service expects')
  })

  it('saves once everything is filled in', async () => {
    const { w } = mountDetail({ form: { auth_kind: 'header', reads: [{ name: 'a', from: '', path: '/api/status', about: '', method: 'GET' as const, body: '', fields: [] }] } })
    await w.get('[data-test="source-name"]').setValue('portainer')
    await w.get('[data-test="source-url"]').setValue('http://192.168.1.5:9000')
    await w.get('[data-test="source-header"]').setValue('X-API-Key')
    await w.get('[data-test="source-secret"]').setValue('ptr_abc')
    expect(w.find('[data-test="source-needed"]').exists()).toBe(false)
    await w.get('[data-test="source-form"]').trigger('submit')
    expect(w.emitted('save')).toHaveLength(1)
  })

  it('opens the read that needs something when Save is pressed', async () => {
    const reads = [{ name: 'a', from: '', path: '/a', about: '', method: 'GET' as const, body: '', fields: [] }, { name: 'b', from: '', path: '', about: '', method: 'GET' as const, body: '', fields: [] }]
    const { w } = mountDetail({ form: { name: 'x', url: 'http://x', reads } })
    await w.get('[data-test="source-form"]').trigger('submit')
    expect((w.get('[data-test="source-read-name"]').element as HTMLInputElement).value).toBe('b')
    expect(w.get('[data-test="source-read-path"]').attributes('aria-invalid')).toBe('true')
  })

  it('shows every read as a name and only the chosen one as an editor', async () => {
    const reads = ['a', 'b', 'c'].map((name) => ({ name, from: '', path: '/' + name, about: '', method: 'GET' as const, body: '', fields: [] }))
    const { w } = mountDetail({ form: { name: 'x', url: 'http://x', reads } })
    const tabs = w.findAll('[data-test="source-read-tab"]')
    expect(w.findAll('[data-test="source-read-tab-name"]').map((t) => t.text())).toEqual(['a', 'b', 'c'])
    expect((w.get('[data-test="source-read-name"]').element as HTMLInputElement).value).toBe('a')
    await tabs[2]!.trigger('click')
    expect((w.get('[data-test="source-read-name"]').element as HTMLInputElement).value).toBe('c')
  })

  it('opens a saved source folded to one line, with no Save until something changed', async () => {
    const { w } = mountDetail({ current: saved() })
    expect(w.get('header').text()).toContain('192.168.50.10:8096')
    expect(w.get('header').text()).not.toContain('source__')
    expect(w.text()).toContain('Authorization key saved')
    expect(w.find('[data-test="source-save-row"]').exists()).toBe(false)
    await w.setProps({ dirty: true })
    expect(w.get('[data-test="source-save"]').attributes('disabled')).toBeUndefined()
    await w.get('[data-test="source-discard"]').trigger('click')
    expect(w.emitted('discard')).toHaveLength(1)
  })

  it('turns a saved source off and removes it from its header', async () => {
    const { w } = mountDetail({ current: saved() })
    await w.get('[data-test="source-toggle"]').trigger('click')
    await w.get('[data-test="source-remove"]').trigger('click')
    expect(w.emitted('toggle')).toHaveLength(1)
    expect(w.emitted('remove')).toHaveLength(1)
  })

  it('tests one read by its name, with the stored key on an edit', async () => {
    const { w } = mountDetail({ current: saved() })
    await w.get('[data-test="source-read-test"]').trigger('click')
    expect(w.emitted('test')).toEqual([['counts']])
  })

  it('asks for the key again when the address moves to another host', async () => {
    const { w } = mountDetail({ current: saved(), dirty: true, form: { url: 'http://elsewhere.example' } })
    expect(w.text()).toContain(SOURCE_SECRET_HOST_CHANGED)
    expect(w.get('[data-test="source-needed"]').text()).toContain('the key')
    await w.get('[data-test="source-form"]').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
  })

  it('adds a value picked from the answer, with a label from its key, and a second click unpicks it', async () => {
    const test: SourceTestAnswer = { ok: true, read: 'counts', answer: { MovieCount: 117, SeriesCount: 2 } }
    const { w, model } = mountDetail({ form: { name: 'jellyfin', url: 'http://x', reads: [{ name: 'counts', from: '', path: '/Items/Counts', about: '', method: 'GET' as const, body: '', fields: [] }] }, test, testedRead: 'counts' })
    const leaves = w.findAll('[data-test="answer-leaf"]')
    expect(leaves.map((l) => l.text())).toEqual([expect.stringContaining('117'), expect.stringContaining('2')])
    await leaves[0]!.trigger('click')
    expect(model.value.reads[0]!.fields).toEqual([{ label: 'Movie count', path: 'MovieCount', unit: '' }])
    expect(w.findAll('[data-test="answer-picked"]')).toHaveLength(1)
    await w.findAll('[data-test="answer-leaf"]')[0]!.trigger('click')
    expect(model.value.reads[0]!.fields).toEqual([])
  })

  it('shows a warning, not a success, when a read answered without any of its values', () => {
    const test: SourceTestAnswer = { ok: true, read: 'counts', warning: 'none of the values is in the answer', values: [{ label: 'x', value: null, missing: true }] }
    const { w } = mountDetail({ form: { name: 'j', url: 'http://x', reads: [{ name: 'counts', from: '', path: '/', about: '', method: 'GET' as const, body: '', fields: [] }] }, test, testedRead: 'counts' })
    expect(w.get('[data-test="source-test"]').attributes('data-tone')).toBe('warning')
    expect(w.text()).toContain('none of the values')
  })

  it('names the unit the service sends in a plain box, with no divide box and no menu', async () => {
    const { w, model } = mountDetail({ form: { name: 'jellyfin', url: 'http://192.168.50.10:8096', reads: [{ name: 'movies', from: '', path: '/m', about: '', method: 'GET' as const, body: '', fields: [{ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: '' }] }] } })
    expect(w.find('[data-test="source-field-divide"]').exists()).toBe(false)
    expect(w.findAll('[data-test="source-reads"] select').filter((s) => s.attributes('data-test') !== 'source-read-method-select')).toHaveLength(0)
    expect(w.get('[data-test="source-unit-hint"]').text()).toContain('ticks')
    await w.get('[data-test="source-field-unit"]').setValue('ticks')
    expect(model.value.reads[0]!.fields[0]).toEqual({ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: 'ticks' })
  })

  it('offers the certificate a failed read presented, and trusting it puts it in the form and tries the read again', async () => {
    const certificate = { pem: '-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----', subject: 'localhost', issuer: 'localhost', self_signed: true, names: ['localhost', '0.0.0.0'], expires: '2030-04-14T15:00:18Z', fingerprint: 'AA:BB:CC' }
    const test: SourceTestAnswer = { ok: false, read: 'stacks', problem: "the service's certificate is not trusted", untrusted: { certificate } }
    const { w, model } = mountDetail({ form: { name: 'pt', url: 'https://192.168.50.10:9443', reads: [{ name: 'stacks', from: '', path: '/api/stacks', about: '', method: 'GET' as const, body: '', fields: [] }] }, test, testedRead: 'stacks' })
    expect(w.get('[data-test="source-untrusted-fingerprint"]').text()).toBe('AA:BB:CC')
    expect(model.value.cert_pem).toBe('')
    await w.get('[data-test="source-untrusted-trust"]').trigger('click')
    await w.vm.$nextTick()
    expect(model.value.cert_pem).toBe(certificate.pem)
    expect(model.value.cert_info).toEqual(certificate)
    expect(w.emitted('test')).toEqual([['stacks']])
    expect(w.emitted('save')).toBeUndefined()
  })

  it('shows the trusted certificate in the Connection, offers to stop trusting it, and says so in the folded line', async () => {
    const info = { pem: '-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----', subject: 'portainer', issuer: 'portainer', expires: '2030-04-14T15:00:18Z', fingerprint: 'AA:BB' }
    const { w, model } = mountDetail({ current: saved({ url: 'https://192.168.50.10:9443', auth_kind: 'none', cert_pem: info.pem, certificate: info }) })
    expect(w.text()).toContain('certificate trusted')
    expect(w.get('[data-test="source-cert-fingerprint"]').text()).toBe('AA:BB')
    await w.get('[data-test="source-cert-remove"]').trigger('click')
    expect(model.value.cert_pem).toBe('')
    expect(w.find('[data-test="source-cert-fingerprint"]').exists()).toBe(false)
  })

  it('has no certificate box for a plain http address, and refuses a pasted key before Save', async () => {
    const { w } = mountDetail({ form: { name: 'j', url: 'http://192.168.50.10:8096', reads: [{ name: 'a', from: '', path: '/a', about: '', method: 'GET' as const, body: '', fields: [] }] } })
    expect(w.find('[data-test="source-certificate"]').exists()).toBe(false)
    await w.get('[data-test="source-url"]').setValue('https://192.168.50.10:9443')
    await w.get('[data-test="source-cert-text"]').setValue('-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----')
    await w.get('[data-test="source-form"]').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    expect(w.text()).toContain('never a key')
  })

  it('adds a value by a typed path under Advanced', async () => {
    const { w, model } = mountDetail({ form: { name: 'j', url: 'http://x', reads: [{ name: 'counts', from: '', path: '/c', about: '', method: 'GET' as const, body: '', fields: [] }] } })
    await w.get('[data-test="source-field-path"]').setValue('Totals.MovieCount')
    await w.get('[data-test="source-field-add"]').trigger('click')
    expect(model.value.reads[0]!.fields).toEqual([{ label: 'Movie count', path: 'Totals.MovieCount', unit: '' }])
  })

  it('signs in with a key in the address: asks for the parameter and says the key never stays in the address', async () => {
    const { w } = mountDetail({ form: { auth_kind: 'query' } })
    const text = w.get('[data-test="source-connection"]').text()
    expect(text).toContain('Parameter name')
    expect(text).toContain('never saved in the address')
    expect(w.get('[data-test="source-header"]').attributes('placeholder')).toBe('X-Plex-Token')
    await w.get('[data-test="source-header"]').setValue('X-Plex-Token')
    expect(w.find('[data-test="source-header"]').exists()).toBe(true)
  })

  it('a read can be a POST: its body box appears, says it is sent once, and a read that follows another stays a GET', async () => {
    const { w } = mountDetail({ current: saved(), form: { reads: [{ name: 'series', from: '', path: '/graphql', about: '', method: 'POST' as const, body: '{"query":"{ x }"}', fields: [] }] } })
    expect(w.get('[data-test="source-read-body-text"]').element).toHaveProperty('value', '{"query":"{ x }"}')
    expect(w.get('[data-test="source-read-body"]').text()).toContain('never retried')
    await w.get('[data-test="source-read-method-select"]').setValue('GET')
    expect(w.find('[data-test="source-read-body"]').exists()).toBe(false)
  })

  it('a read that follows another may be a POST: its value goes in the body (ADR-0149)', async () => {
    const reads = [
      { name: 'devices', from: '', path: '/devices', about: '', method: 'GET' as const, body: '', fields: [{ label: 'Device', path: 'devices[0].uuid' }] },
      { name: 'status', from: 'devices', path: '/status', about: '', method: 'GET' as const, body: '', fields: [] },
    ]
    const { w, model } = mountDetail({ current: saved({ reads }), form: { reads } })
    await w.findAll('[data-test="source-read-tab"]')[1]!.trigger('click')
    const select = w.findAll('[data-test="source-read-method-select"]').slice(-1)[0]!
    expect(select.attributes('disabled')).toBeUndefined()
    await select.setValue('POST')
    expect(model.value.reads[1]!.method).toBe('POST')
  })

  it('links a saved source to the panel builder, and says to save first while the form has unsaved changes', () => {
    const { w } = mountDetail({ current: saved() })
    const link = w.get('[data-test="source-make-panel"]').getComponent(RouterLinkStub)
    expect(link.props('to')).toMatchObject({ query: { section: 'panels', panel: 'new', source: 'jellyfin' } })
    const dirty = mountDetail({ current: saved(), dirty: true })
    expect(dirty.w.get('[data-test="source-make-panel"]').text()).toBe('Save the source first, then make a panel from it.')
  })

  it('lists each read with how its last test went and tests them all on one press', async () => {
    const test: SourceTestAnswer = { ok: true, read: 'week', asked: '/daily?start=2026-12-10', size: 2048, answer: [{ calendarDate: '2026-12-10', totalSteps: 9120 }] }
    const reads = ['week', 'sleep'].map((name) => ({ name, from: '', path: `/${name}`, about: '', method: 'GET' as const, body: '', fields: [] }))
    const { w } = mountDetail({ current: saved(), form: { reads }, test, testedRead: 'week' })
    const tabs = w.findAll('[data-test="source-read-tab"]')
    expect(tabs.map((t) => t.attributes('data-state'))).toEqual(['ok', 'untested'])
    expect(tabs[0]!.text()).toContain('2 KB')
    expect(w.get('[data-test="source-test-asked"]').text()).toContain('Asked /daily?start=2026-12-10')
    await w.get('[data-test="source-test-all"]').trigger('click')
    expect(w.emitted('test-all')).toHaveLength(1)
  })

  it('draws a list of objects as a table and picks a cell with its row', async () => {
    const test: SourceTestAnswer = { ok: true, read: 'week', answer: [{ calendarDate: '2026-12-10', sleepingSeconds: 25000 }, { calendarDate: '2026-12-11', sleepingSeconds: 26000 }] }
    const { w, model } = mountDetail({ form: { name: 'garmin', url: 'http://x', reads: [{ name: 'week', from: '', path: '/w', about: '', method: 'GET' as const, body: '', fields: [] }] }, test, testedRead: 'week' })
    const cells = w.findAll('[data-test="answer-cell"]')
    expect(cells).toHaveLength(4)
    await cells[3]!.trigger('click')
    expect(model.value.reads[0]!.fields).toEqual([{ label: 'Sleeping seconds', path: '[1].sleepingSeconds', unit: 's' }])
  })

  it('says a read may have moved and offers to find reads again, with the search already open', async () => {
    const { w } = mountDetail({ current: saved({ moved: ['counts'] }) })
    expect(w.get('[data-test="source-moved"]').text()).toContain('The read counts answered before and now says not found')
    expect(w.get('[data-test="source-discover-toggle"]').text()).toBe('Find reads again')
    expect(w.find('[data-test="source-discover-panel"]').exists()).toBe(true)
    const quiet = mountDetail({ current: saved() })
    expect(quiet.w.find('[data-test="source-moved"]').exists()).toBe(false)
    expect(quiet.w.get('[data-test="source-discover-toggle"]').text()).toBe('Find reads')
  })

  describe('known services (ADR-0146)', () => {
    const garmin: SourcePreset = {
      id: 'garmin', title: 'Garmin Connect', about: 'Your own health data', key_help: 'In Garmin Connect, make a key.', key_url: 'https://connect.garmin.com/app/settings/personalApiToken', note: 'Kept for panels only.',
      entry: saved({ name: 'garmin', url: 'https://personal.connectapi.garmin.com', host: 'personal.connectapi.garmin.com', auth_kind: 'exchange', auth_header: undefined, token_path: '/token', token_scheme: 'ApiKey', has_secret: false, every: 900, panels_only: true, reads: [{ name: 'today', path: '/s?d={date:today}' }], tool: 'source__garmin' }),
    }

    it('offers them on a blank new form, fills the form from one and says where to make the key', async () => {
      const { w, model } = mountDetail({ presets: [garmin] })
      expect(w.findAll('[data-test="source-preset"]')).toHaveLength(1)
      await w.get('[data-test="source-preset-use"]').trigger('click')
      expect(model.value).toMatchObject({ name: 'garmin', auth_kind: 'exchange', token_scheme: 'ApiKey', every: 900, panels_only: true, preset: 'garmin' })
      expect(w.find('[data-test="source-presets"]').exists()).toBe(false)
      const help = w.get('[data-test="source-preset-help"]')
      expect(help.text()).toContain('make a key')
      expect(help.get('[data-test="source-preset-key"]').attributes('href')).toBe(garmin.key_url)
      expect(help.get('[data-test="source-preset-key"]').attributes('rel')).toContain('noopener')
      expect(w.find('[data-test="source-exchange"]').exists()).toBe(true)
      expect(w.get('[data-test="source-date-hint"]').text()).toContain('{date:today}')
    })

    it('starts a new source with a chooser by category and shows the form only once a choice is made', async () => {
      const { w } = mountDetail({ presets: [{ ...garmin, entry: { ...garmin.entry, category: 'health' } }] })
      const chooser = w.get('[data-test="source-presets"]')
      expect(chooser.text()).toContain('Health & fitness')
      expect(w.find('[data-test="source-connection"]').exists()).toBe(false)
      expect(w.find('[data-test="source-save-row"]').exists()).toBe(false)
      await w.get('[data-test="source-any"]').trigger('click')
      expect(w.find('[data-test="source-presets"]').exists()).toBe(false)
      expect(w.find('[data-test="source-connection"]').exists()).toBe(true)
      await w.get('[data-test="source-choose-again"]').trigger('click')
      expect(w.find('[data-test="source-presets"]').exists()).toBe(true)
    })

    it('leaves the add from the chooser with Cancel', async () => {
      const { w } = mountDetail({ presets: [garmin] })
      await w.get('[data-test="source-chooser-cancel"]').trigger('click')
      expect(w.emitted('cancel')).toHaveLength(1)
    })

    it('sets the category from the Connection section', async () => {
      const { w, model } = mountDetail()
      await w.get('[data-test="source-any"]').trigger('click')
      await w.get('[data-test="source-category"]').setValue('media')
      expect(model.value.category).toBe('media')
    })

    it('never offers them over something typed or on a saved source', () => {
      expect(mountDetail({ presets: [garmin], form: { name: 'x' } }).w.find('[data-test="source-presets"]').exists()).toBe(false)
      expect(mountDetail({ presets: [garmin], current: saved() }).w.find('[data-test="source-presets"]').exists()).toBe(false)
    })

    it('switches the chat off and back from the Use section', async () => {
      const { w, model } = mountDetail({ form: { panels_only: true } })
      const toggle = w.get('[data-test="source-chat"] input[role="switch"]')
      expect((toggle.element as HTMLInputElement).checked).toBe(false)
      await toggle.setValue(true)
      expect(model.value.panels_only).toBe(false)
    })

    it('says when the key ends within a day', () => {
      const { w } = mountDetail({ current: saved({ auth_kind: 'exchange', token_path: '/t', token_scheme: 'ApiKey', key_ends_soon: true }) })
      expect(w.get('[data-test="source-key-ends-soon"]').text()).toContain('ends within a day')
    })
  })

  describe('a cloud service that signs in with steps (ADR-0149)', () => {
    const signIn = {
      secrets: ['email', 'password'],
      values: [{ name: 'app_key', value: 'app-1' }],
      steps: [
        { name: 'login', method: 'POST' as const, url: 'https://accounts.eu1.gigya.com/accounts.login', body: 'form' as const,
          fields: [{ name: 'loginID', value: '{secret:email}' }, { name: 'password', value: '{secret:password}' }], results: [{ name: 'session', path: 'sessionInfo.sessionToken' }] },
        { name: 'token', method: 'POST' as const, url: 'https://api.example.com/prod/c/login', headers: [{ name: 'idtoken', value: '{step:session}' }],
          results: [{ name: 'access_token', path: 'access_token' }, { name: 'user_id', from: 'claim' as const, path: 'access_token.username', plain: true }] },
      ],
      send: [{ name: 'Authorization', value: 'Bearer {step:access_token}' }],
    }
    const blueair: SourcePreset = {
      id: 'blueair', title: 'Blueair air purifier', about: 'Your purifiers', key_help: 'Sign in with your Blueair app account.', key_url: '',
      entry: saved({ name: 'blueair', url: 'https://api.example.com/prod', host: 'api.example.com', auth_kind: 'steps', auth_header: undefined, has_secret: false, sign_in: signIn, every: 300, panels_only: true, reads: [{ name: 'devices', path: '/c/registered-devices' }], tool: 'source__blueair' }),
    }

    it('starts from a cloud service: asks only for the account, says where each secret goes, and folds the steps away', async () => {
      const { w, model } = mountDetail({ presets: [blueair] })
      expect(w.get('[data-test="source-presets"]').text()).toContain('Cloud services')
      await w.get('[data-test="source-preset-use"]').trigger('click')
      expect(model.value).toMatchObject({ auth_kind: 'steps', sign_in: signIn, secrets: {} })
      expect(w.find('[data-test="source-preset-key"]').exists()).toBe(false)
      const account = w.get('[data-test="sign-in-account"]')
      // No native email check (a user name is no email) and nothing the browser fills from, or saves as, this site's own login.
      expect(account.get('[data-test="sign-in-secret-email"]').attributes()).toMatchObject({ type: 'text', inputmode: 'email', autocomplete: 'off' })
      expect(account.get('[data-test="sign-in-secret-password"]').attributes()).toMatchObject({ type: 'password', autocomplete: 'new-password' })
      expect(account.text()).toContain('Sent only to accounts.eu1.gigya.com')
      const how = w.findAll('[data-test="source-sign-in"] button[aria-expanded]').find((b) => b.text().includes('How it signs in'))!
      expect(how.attributes('aria-expanded')).toBe('false')
      expect(how.text()).toContain('2 steps · accounts.eu1.gigya.com')
      await w.get('[data-test="sign-in-show-password"]').trigger('click')
      expect(w.get('[data-test="sign-in-secret-password"]').attributes('type')).toBe('text')
    })

    it('needs both secrets before a test, and keeps them out of the steps', async () => {
      const { w, model } = mountDetail({ presets: [blueair] })
      await w.get('[data-test="source-preset-use"]').trigger('click')
      expect(w.get('[data-test="source-test-all"]').attributes('disabled')).toBeDefined()
      await w.get('[data-test="sign-in-secret-email"]').setValue('me@example.com')
      await w.get('[data-test="sign-in-secret-password"]').setValue('pw')
      expect(model.value.secrets).toEqual({ email: 'me@example.com', password: 'pw' })
      expect(JSON.stringify(model.value.sign_in)).not.toContain('pw')
      expect(w.get('[data-test="source-test-all"]').attributes('disabled')).toBeUndefined()
    })

    it('says which account values are still needed, never "the key"', async () => {
      const { w } = mountDetail({ presets: [blueair] })
      await w.get('[data-test="source-preset-use"]').trigger('click')
      const needed = w.get('[data-test="source-needed"]').text()
      expect(needed).toContain('email and password')
      expect(needed).not.toContain('key')
    })

    it('a saved account is kept until a step sends a secret somewhere new', async () => {
      const current = saved({ auth_kind: 'steps', auth_header: undefined, sign_in: signIn, has_secret: true })
      const { w } = mountDetail({ current })
      expect(w.get('[data-test="sign-in-account"]').text()).toContain('keep the stored ones')
      const moved = formOf(current)
      moved.sign_in!.steps[0]!.url = 'https://evil.example/login'
      const again = mountDetail({ current, form: { sign_in: moved.sign_in } })
      expect(again.w.get('[data-test="sign-in-account"]').text()).toContain('type them all again')
    })

    it('edits the steps: adds one up to four, moves one up, and says why Add stops', async () => {
      const { w, model } = mountDetail({ form: { name: 'x', url: 'https://api.example.com', auth_kind: 'steps', sign_in: signIn, secrets: {} } })
      await w.findAll('[data-test="source-sign-in"] button[aria-expanded]').find((b) => b.text().includes('How it signs in'))!.trigger('click')
      await w.get('[data-test="sign-in-add-step"]').trigger('click')
      await w.get('[data-test="sign-in-add-step"]').trigger('click')
      expect(model.value.sign_in!.steps).toHaveLength(4)
      expect(w.get('[data-test="sign-in-add-step"]').attributes('disabled')).toBeDefined()
      expect(w.get('[data-test="sign-in-steps-full"]').text()).toContain('at most 4')
      await w.get('[data-test="sign-in-step-1"] [data-test="sign-in-step-up"]').trigger('click')
      expect(model.value.sign_in!.steps.map((s) => s.name)).toEqual(['token', 'login', 'step-3', 'step-4'])
    })

    it('shows each step of a test: what worked, what it kept, plain values only', () => {
      const test: SourceTestAnswer = { ok: false, read: 'devices', problem: 'the service did not accept the sign-in', steps: [
        { name: 'login', ok: true, found: ['session'] },
        { name: 'token', ok: false, error: 'the service did not accept the sign-in' },
      ] }
      const { w } = mountDetail({ current: saved({ auth_kind: 'steps', sign_in: signIn, reads: [{ name: 'devices', path: '/c/registered-devices' }] }), test, testedRead: 'devices' })
      const rows = w.findAll('[data-test^="sign-in-outcome-"]')
      expect(rows).toHaveLength(2)
      expect(rows[0]!.text()).toContain('Kept session')
      expect(rows[1]!.attributes('data-ok')).toBe('false')
      expect(rows[1]!.text()).toContain('did not accept')
    })
  })
})
