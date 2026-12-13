import { describe, expect, it, afterEach } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'

import CapabilitySheet from '../../../../components/AgentIde/assistant/CapabilitySheet.vue'
import AssistantHome from '../../../../components/AgentIde/assistant/AssistantHome.vue'
import type { CapabilityPanel } from '../../../../types/capabilities'

const PANEL: CapabilityPanel = {
  ready: 2, needs_you: 1, off: 1,
  areas: [
    { id: 'files', title: 'Files', summary: 'ws only', items: [{ label: 'Read files', status: 'ready', tool: 'read_file', try: 'List the files in my workspace' }] },
    { id: 'network', title: 'Network', summary: 'no scan ranges yet', items: [
      { label: 'Scan a device', status: 'needs_you', fix: 'Add a scan range in Network settings.', fix_to: 'scan_ranges' },
      { label: 'Shares checks', status: 'off', fix: 'Not built yet.' },
    ] },
  ],
}

const mounted: VueWrapper[] = []
afterEach(() => { mounted.splice(0).forEach((w) => w.unmount()); document.body.innerHTML = '' })

function mountSheet(props: Partial<InstanceType<typeof CapabilitySheet>['$props']> = {}) {
  const w = mount(CapabilitySheet, {
    props: { open: true, panel: PANEL, loading: false, error: '', compact: true, workspaceId: 'ws', ...props },
    global: { stubs: { Icon: true, teleport: true, RouterLink: { props: ['to'], template: '<a :data-test="$attrs[\'data-test\'] ?? \'capability-fix-link\'"><slot /></a>' } } },
    attachTo: document.body,
  })
  mounted.push(w)
  return w
}

describe('CapabilitySheet: asked lines', () => {
  it('links an asked line to the screen where its tool is turned on, only when there is one', () => {
    const w = mountSheet({ panel: { ...PANEL, asked: [{ text: 'Needed radio_digest, which is off', count: 3, fix_to: 'guardrails' }, { text: 'Needed a schedule it could not read', count: 1 }] } })
    const links = w.get('[data-test="capability-asked"]').findAll('[data-test="capability-asked-link"]')
    expect(links).toHaveLength(1)
    expect(links[0]!.text()).toBe('Open guardrails')
  })
})

describe('CapabilitySheet: find, needs-you and the header', () => {
  it('finds an area by its title or summary and then shows every one of its lines', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-find"]').setValue('network')
    expect(w.findAll('[data-test="capability-area"]')).toHaveLength(1)
    expect(w.findAll('[data-test="capability-item"]').map((i) => i.text())).toEqual([expect.stringContaining('Scan a device'), expect.stringContaining('Shares checks')])
    await w.get('[data-test="capability-find"]').setValue('no scan ranges')
    expect(w.findAll('[data-test="capability-area"]')).toHaveLength(1)
  })

  it('says how many lines wait on the owner in one quiet line, and Show lists them with their fix link', async () => {
    const w = mountSheet()
    const line = w.get('[data-test="capability-needs"]')
    expect(line.text()).toContain('1 needs you')
    expect(w.find('[data-test="capability-needs-list"]').exists()).toBe(false)
    await w.get('[data-test="capability-needs-toggle"]').trigger('click')
    const list = w.get('[data-test="capability-needs-list"]')
    expect(list.text()).toContain('Scan a device')
    expect(list.find('[data-test="capability-fix-link"]').exists()).toBe(true)
  })

  it('has no needs-you line when nothing waits, and none while searching', async () => {
    const calm = mountSheet({ panel: { ...PANEL, needs_you: 0, areas: [PANEL.areas[0]!] } })
    expect(calm.find('[data-test="capability-needs"]').exists()).toBe(false)
    const w = mountSheet()
    await w.get('[data-test="capability-find"]').setValue('scan')
    expect(w.find('[data-test="capability-needs"]').exists()).toBe(false)
  })

  it('counts what is off in the header too', () => {
    expect(mountSheet().text()).toContain('2 ready · 1 need you · 1 off')
  })
})

describe('CapabilitySheet', () => {
  it('shows what was asked for and could not be set up, folded, only when there is something', () => {
    expect(mountSheet().find('[data-test="capability-asked"]').exists()).toBe(false)
    const w = mountSheet({ panel: { ...PANEL, asked: [{ text: 'Needed radio_digest, which is off or only works in your own chat', count: 3 }] } })
    const asked = w.get('[data-test="capability-asked"]')
    expect((asked.element as HTMLDetailsElement).open).toBe(false)
    expect(asked.text()).toContain('radio_digest')
    expect(asked.text()).toContain('×3')
  })

  it('starts with every area closed, each with its ready count and a dot where something waits on the owner', () => {
    const w = mountSheet()
    const areas = w.findAll('[data-test="capability-area"]')
    expect(areas.map((d) => (d.element as HTMLDetailsElement).open)).toEqual([false, false])
    expect(areas.map((a) => a.get('[data-test="capability-area-count"]').text())).toEqual(['1 ready', '0 ready'])
    expect(areas.map((a) => a.find('[data-test="capability-area-waits"]').exists())).toEqual([false, true])
    expect(w.text()).toContain('2 ready · 1 need you')
  })

  it('says how many things are worth a look, and opens them on Show: a sentence is used, a screen is a link', async () => {
    const look = [
      { text: 'nightly-scan failed', to: 'automations' as const, note: 'today 02:00' },
      { text: '2 new devices on the network', say: 'Scan 192.168.50.31', note: 'Doorbell' },
    ]
    const w = mountSheet({ panel: { ...PANEL, look } })
    expect(w.get('[data-test="capability-look"]').text()).toContain('2 things worth a look')
    expect(w.find('[data-test="capability-look-list"]').exists()).toBe(false)
    await w.get('[data-test="capability-look-toggle"]').trigger('click')
    expect(w.get('[data-test="capability-look-link"]').text()).toBe('nightly-scan failed')
    await w.get('[data-test="capability-look-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['Scan 192.168.50.31']])
    expect(mountSheet().find('[data-test="capability-look"]').exists()).toBe(false)
  })

  it('finds lines across the areas, opens the areas that match and hides the rest', async () => {
    const w = mountSheet()
    const find = w.get('[data-test="capability-find"]')
    await find.setValue('device')
    const areas = w.findAll('[data-test="capability-area"]')
    expect(areas).toHaveLength(1)
    expect((areas[0]!.element as HTMLDetailsElement).open).toBe(true)
    expect(w.findAll('[data-test="capability-item"]').map((i) => i.text())).toEqual([expect.stringContaining('Scan a device')])
    await find.setValue('nothing like it')
    expect(w.findAll('[data-test="capability-area"]')).toHaveLength(0)
    expect(w.get('[data-test="capability-find-none"]').text()).toContain('nothing like it')
    await find.setValue('')
    expect(w.findAll('[data-test="capability-area"]')).toHaveLength(2)
  })

  it('finds a line by one of its further sentences, not only by its label', async () => {
    const svc = { id: 'services', title: 'Your services', summary: '1 of 1 ready', items: [{ label: 'Read jellyfin (HTTP source)', status: 'ready' as const, try: 'What does jellyfin say about counts?', more: [{ say: 'Make a dashboard panel from jellyfin' }] }] }
    const w = mountSheet({ panel: { ...PANEL, areas: [...PANEL.areas, svc] } })
    await w.get('[data-test="capability-find"]').setValue('dashboard')
    expect(w.findAll('[data-test="capability-item"]')).toHaveLength(1)
    expect(w.findAll('[data-test="capability-more-use"]')).toHaveLength(1)
  })

  it('links a line to the place where it is fixed, and closes when followed', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-find"]').setValue('scan')
    await w.get('[data-test="capability-fix-link"]').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('closes on Escape and on the scrim', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-sheet"]').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('keeps Tab inside: the last control wraps to the first, Shift+Tab from the first to the last', async () => {
    const w = mountSheet()
    const close = w.get('[data-test="capability-close"]').element as HTMLElement
    const summaries = w.findAll('summary').map((s) => s.element as HTMLElement)
    const lastStop = summaries[summaries.length - 1]!
    const dialog = w.get('[role="dialog"]')
    lastStop.focus()
    await dialog.trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(close)
    await dialog.trigger('keydown', { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(lastStop)
  })

  it('pulls focus back in when it was outside', async () => {
    const w = mountSheet()
    ;(document.activeElement as HTMLElement | null)?.blur()
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(w.get('[data-test="capability-close"]').element)
  })

  it('says when it is loading, and when it failed', () => {
    expect(mountSheet({ panel: null, loading: true }).text()).toContain('Loading')
    expect(mountSheet({ panel: null, error: 'The list could not be loaded.' }).get('[role="alert"]').text()).toContain('could not be loaded')
  })

  it('renders nothing while closed', () => {
    expect(mountSheet({ open: false }).find('[data-test="capability-sheet"]').exists()).toBe(false)
  })
})

describe('using a line', () => {
  it('a ready line says what it will say, never shows the tool id, and hands the sentence up and closes', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-find"]').setValue('files')
    expect(w.text()).not.toContain('read_file')
    expect(w.get('[data-test="capability-try"]').text()).toContain('List the files in my workspace')
    await w.get('[data-test="capability-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['List the files in my workspace']])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('a line waiting on the owner is a link to its fix, not a sentence', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-find"]').setValue('a')
    expect(w.findAll('[data-test="capability-use"]')).toHaveLength(1)
    expect(w.find('[data-test="capability-fix-link"]').exists()).toBe(true)
  })
})

describe('AssistantHome', () => {
  const stubs = { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="home-fix"><slot /></a>' } }

  it('on a roomy screen opens minimal: the heading and one row of area names, no lines', () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: false, workspaceId: 'ws' }, global: { stubs } })
    expect(w.findAll('[data-test="home-area"]').map((a) => a.text())).toEqual(['Files', expect.stringContaining('Network')])
    expect(w.find('[data-test="home-area-lines"]').exists()).toBe(false)
    expect(w.find('[data-test="capability-item"]').exists()).toBe(false)
    expect(w.findAll('[data-test="home-area-waits"]')).toHaveLength(1)
    expect(w.find('[data-test="home-open"]').exists()).toBe(false)
  })

  it('opens one area at a time beneath the row; a ready line hands its sentence up and a waiting line links to its fix', async () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: false, workspaceId: 'ws' }, global: { stubs } })
    const [files, network] = w.findAll('[data-test="home-area"]')
    await files!.trigger('click')
    expect(files!.attributes('aria-expanded')).toBe('true')
    await w.get('[data-test="capability-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['List the files in my workspace']])
    await network!.trigger('click')
    expect(files!.attributes('aria-expanded')).toBe('false')
    expect(w.find('[data-test="capability-fix-link"]').exists()).toBe(true)
    expect(w.get('[data-test="capability-off"]').text()).toContain('Shares checks')
    await network!.trigger('click')
    expect(w.find('[data-test="home-area-lines"]').exists()).toBe(false)
  })

  it('the magnifier opens the sheet', async () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: false, workspaceId: 'ws' }, global: { stubs } })
    await w.get('[data-test="home-find"]').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('on a phone shows the quiet line and one button, and lists nothing', async () => {
    const look = [{ text: '3 new findings in the last audit', say: 'Explain the 3 new findings from the last network audit' }]
    const w = mount(AssistantHome, { props: { panel: { ...PANEL, look }, compact: true }, global: { stubs } })
    expect(w.find('[data-test="home-area"]').exists()).toBe(false)
    expect(w.get('[data-test="capability-look"]').text()).toContain('1 thing worth a look')
    await w.get('[data-test="home-open"]').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('a reply without areas shows the heading only and never breaks the chat', async () => {
    const w = mount(AssistantHome, { props: { panel: {} as CapabilityPanel, compact: false }, global: { stubs } })
    expect(w.get('h3').text()).toBe('What would you like to do?')
    expect(w.findAll('[data-test="home-area"]')).toHaveLength(0)
    await w.setProps({ panel: { ...PANEL, areas: [{ id: 'x', title: 'X', summary: '', items: undefined as never }] } })
    expect(w.findAll('[data-test="home-area"]')).toHaveLength(1)
  })

  it('shows no row while the panel has not loaded', () => {
    const w = mount(AssistantHome, { props: { panel: null, compact: false }, global: { stubs } })
    expect(w.find('[data-test="home-areas"]').exists()).toBe(false)
  })
})
