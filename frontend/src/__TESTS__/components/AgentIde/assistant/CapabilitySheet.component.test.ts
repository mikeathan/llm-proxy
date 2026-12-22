import { describe, expect, it, afterEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

import CapabilitySheet from '../../../../components/AgentIde/assistant/CapabilitySheet.vue'
import AssistantHome from '../../../../components/AgentIde/assistant/AssistantHome.vue'
import type { CapabilityPanel } from '../../../../types/capabilities'

const PANEL: CapabilityPanel = {
  ready: 2, needs_you: 1, off: 1,
  ideas: [
    { id: 'make', title: 'Make something to use', ideas: [
      { title: 'Calculator', say: 'Build a widget: a calculator', tool: 'propose_widget' }, { title: 'Snake game', say: 'Build a widget: a snake game', tool: 'propose_widget' }] },
    { id: 'check', title: 'Check your computer', ideas: [{ title: 'Your files', say: 'List the files in my workspace', tool: 'read_file' }] },
  ],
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

const section = (w: VueWrapper, name: string) => w.findAll('[data-test="capability-section"]').find((b) => b.text().startsWith(name))!
const find = (w: VueWrapper, text: string) => w.get('input[type="search"]').setValue(text)
const titles = (w: VueWrapper) => w.findAll('[data-test="capability-idea"]').map((i) => i.get('span span').text())

describe('CapabilitySheet: ideas', () => {
  it('opens on the examples, by what they are for; one puts its sentence in the box with its draft tool, and closes', async () => {
    const w = mountSheet()
    expect(w.findAll('[data-test="capability-ideas"]').map((g) => g.attributes('aria-label'))).toEqual(['Make something to use', 'Check your computer'])
    expect(titles(w)).toEqual(['Calculator', 'Snake game', 'Your files'])
    expect(w.find('[data-test="capability-item"]').exists()).toBe(false)
    await w.findAll('[data-test="capability-idea"]')[0]!.trigger('click')
    await w.findAll('[data-test="capability-idea"]')[2]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a widget: a calculator', 'propose_widget'], ['List the files in my workspace']])
    expect(w.emitted('close')).toHaveLength(2)
  })

  it('says where to look when there is no example yet', () => {
    expect(mountSheet({ panel: { ...PANEL, ideas: undefined } }).text()).toContain('No examples yet')
  })

  it('says how many things are worth a look, and opens them on Show: a sentence is used, a screen is a link', async () => {
    const look = [
      { text: 'nightly-scan failed', to: 'automations' as const, note: 'today 02:00' },
      { text: '2 new devices on the network', say: 'Scan 192.168.50.31', note: 'Doorbell' },
    ]
    const w = mountSheet({ panel: { ...PANEL, look } })
    expect(w.get('[data-test="capability-look"]').text()).toContain('2 things worth a look')
    await w.get('[data-test="capability-look-toggle"]').trigger('click')
    expect(w.get('[data-test="capability-look-link"]').text()).toBe('nightly-scan failed')
    await w.get('[data-test="capability-look-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['Scan 192.168.50.31']])
  })
})

describe('CapabilitySheet: sections', () => {
  it('shows one area at a time and marks the one that is open', async () => {
    const w = mountSheet()
    expect(w.findAll('[data-test="capability-section"]').map((b) => b.text())).toEqual(['Ideas', 'Files', 'Network', 'To set up1'])
    await section(w, 'Files').trigger('click')
    expect(section(w, 'Files').attributes('aria-current')).toBe('page')
    expect(section(w, 'Ideas').attributes('aria-current')).toBeUndefined()
    expect(w.findAll('[data-test="capability-item"]').map((i) => i.text())).toEqual([expect.stringContaining('Read files')])
    expect(w.text()).not.toContain('read_file')
  })

  it('gathers what waits on the owner, and what was asked for and could not be set up, in one section with their links', async () => {
    const w = mountSheet({ panel: { ...PANEL, asked: [{ text: 'Needed radio_digest, which is off', count: 3, fix_to: 'guardrails' }, { text: 'Needed a schedule it could not read', count: 1 }] } })
    expect(w.find('[data-test="capability-asked"]').exists()).toBe(false)
    await section(w, 'To set up').trigger('click')
    expect(w.findAll('[data-test="capability-item"]').map((i) => i.text())).toEqual([expect.stringContaining('Scan a device')])
    expect(w.get('[data-test="capability-asked"]').text()).toContain('×3')
    expect(w.findAll('[data-test="capability-asked-link"]').map((l) => l.text())).toEqual(['Open guardrails'])
    await w.get('[data-test="capability-fix-link"]').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('has no such section when nothing waits', () => {
    expect(section(mountSheet({ panel: { ...PANEL, needs_you: 0, areas: [PANEL.areas[0]!] } }), 'To set up')).toBeUndefined()
  })

  it('goes back to the ideas when the open section is gone, and each time it is opened', async () => {
    const w = mountSheet()
    await section(w, 'Network').trigger('click')
    await w.setProps({ panel: { ...PANEL, areas: [PANEL.areas[0]!] } })
    expect(titles(w)).toHaveLength(3)
    await section(w, 'Files').trigger('click')
    await w.setProps({ open: false })
    await w.setProps({ open: true })
    expect(titles(w)).toHaveLength(3)
  })
})

describe('CapabilitySheet: search', () => {
  it('looks through the examples and every area at once, by words in any order', async () => {
    const w = mountSheet()
    await section(w, 'Network').trigger('click')
    await find(w, 'game widget')
    expect(titles(w)).toEqual(['Snake game'])
    await find(w, 'files')
    expect(titles(w)).toEqual(['Your files'])
    expect(w.findAll('[data-test="capability-area"]')).toHaveLength(1)
    await find(w, 'device scan')
    expect(w.findAll('[data-test="capability-item"]').map((i) => i.text())).toEqual([expect.stringContaining('Scan a device')])
  })

  it('finds an area by its name or summary and shows every one of its lines', async () => {
    const w = mountSheet()
    await find(w, 'no scan ranges')
    expect(w.findAll('[data-test="capability-item"]')).toHaveLength(2)
  })

  it('says when nothing matches, and picking a section ends the search', async () => {
    const w = mountSheet()
    await find(w, 'nothing like it')
    expect(w.get('[data-test="capability-find-none"]').text()).toContain('nothing like it')
    await section(w, 'Files').trigger('click')
    expect((w.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(w.findAll('[data-test="capability-item"]')).toHaveLength(1)
  })
})

describe('CapabilitySheet', () => {
  it('closes on Escape and on the scrim', async () => {
    const w = mountSheet()
    await w.get('[data-test="capability-sheet"]').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('keeps Tab inside: the last control wraps to the first, Shift+Tab from the first to the last', async () => {
    const w = mountSheet()
    const close = w.get('[data-test="capability-close"]').element as HTMLElement
    const lastStop = w.findAll('[data-test="capability-idea"]').pop()!.element as HTMLElement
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

  it('puts the cursor in the search on a roomy screen, and not on a phone, where it would bring up the keyboard', async () => {
    for (const [compact, tag] of [[false, 'INPUT'], [true, 'BUTTON']] as const) {
      const w = mountSheet({ open: false, compact })
      await w.setProps({ open: true })
      await flushPromises()
      expect(document.activeElement?.tagName).toBe(tag)
      w.unmount()
      mounted.pop()
    }
  })

  it('renders nothing while closed', () => {
    expect(mountSheet({ open: false }).find('[data-test="capability-sheet"]').exists()).toBe(false)
  })
})

describe('AssistantHome', () => {
  const mountHome = (panel: CapabilityPanel | null, compact = false) => mount(AssistantHome, { props: { panel, compact }, global: { stubs: { Icon: true, RouterLink: true } } })

  it('on a roomy screen shows one example of each purpose first, then more, and the way to all of them', async () => {
    const w = mountHome(PANEL)
    expect(w.findAll('[data-test="capability-idea"]').map((i) => i.text())).toEqual([expect.stringContaining('Calculator'), expect.stringContaining('Your files'), expect.stringContaining('Snake game')])
    await w.findAll('[data-test="capability-idea"]')[0]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a widget: a calculator', 'propose_widget']])
    await w.get('[data-test="home-open"]').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('shows six examples at most', () => {
    const many = Array.from({ length: 4 }, (_, g) => ({ id: `g${g}`, title: 'G', ideas: [1, 2, 3].map((n) => ({ title: `${g}-${n}`, say: `say ${g}-${n}` })) }))
    expect(mountHome({ ...PANEL, ideas: many }).findAll('[data-test="capability-idea"]')).toHaveLength(6)
  })

  it('on a phone shows the quiet line and one button, and lists nothing', async () => {
    const look = [{ text: '3 new findings in the last audit', say: 'Explain the 3 new findings from the last network audit' }]
    const w = mountHome({ ...PANEL, look }, true)
    expect(w.find('[data-test="capability-idea"]').exists()).toBe(false)
    expect(w.get('[data-test="capability-look"]').text()).toContain('1 thing worth a look')
    await w.get('[data-test="home-open"]').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('never breaks the chat on a reply without ideas, or none yet', () => {
    for (const panel of [{} as CapabilityPanel, null]) {
      const w = mountHome(panel)
      expect(w.get('h3').text()).toBe('What would you like to do?')
      expect(w.find('[data-test="home-ideas"]').exists()).toBe(false)
    }
  })
})
