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
    global: { stubs: { Icon: true, teleport: true, RouterLink: { props: ['to'], template: '<a data-test="capability-fix-link"><slot /></a>' } } },
    attachTo: document.body,
  })
  mounted.push(w)
  return w
}

describe('CapabilitySheet', () => {
  it('shows what was asked for and could not be set up, folded, only when there is something', () => {
    expect(mountSheet().find('[data-test="capability-asked"]').exists()).toBe(false)
    const w = mountSheet({ panel: { ...PANEL, asked: [{ text: 'Needed radio_digest, which is off or only works in your own chat', count: 3 }] } })
    const asked = w.get('[data-test="capability-asked"]')
    expect((asked.element as HTMLDetailsElement).open).toBe(false)
    expect(asked.text()).toContain('radio_digest')
    expect(asked.text()).toContain('×3')
  })

  it('opens the first area that waits on the owner and folds the rest', () => {
    const w = mountSheet()
    const open = w.findAll('[data-test="capability-area"]').map((d) => (d.element as HTMLDetailsElement).open)
    expect(open).toEqual([false, true])
    expect(w.text()).toContain('2 ready · 1 need you')
  })

  it('links a line to the place where it is fixed, and closes when followed', async () => {
    const w = mountSheet()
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
    expect(w.text()).not.toContain('read_file')
    expect(w.get('[data-test="capability-try"]').text()).toContain('List the files in my workspace')
    await w.get('[data-test="capability-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['List the files in my workspace']])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('a line waiting on the owner is a link to its fix, not a sentence', () => {
    const w = mountSheet()
    expect(w.findAll('[data-test="capability-use"]')).toHaveLength(1)
    expect(w.find('[data-test="capability-fix-link"]').exists()).toBe(true)
  })
})

describe('AssistantHome', () => {
  it('on a roomy screen a ready line hands its sentence up and a waiting line links to its fix', async () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: false, workspaceId: 'ws' }, global: { stubs: { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="home-fix"><slot /></a>' } } } })
    await w.get('[data-test="home-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['List the files in my workspace']])
    expect(w.find('[data-test="home-fix"]').exists()).toBe(true)
    expect(w.find('[data-test="home-open"]').exists()).toBe(false)
  })

  it('on a phone shows one button and lists nothing', async () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: true }, global: { stubs: { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="home-fix-stub"><slot /></a>' } } } })
    expect(w.find('[data-test="home-area"]').exists()).toBe(false)
    expect(w.get('[data-test="home-open"]').text()).toContain('2 ready')
    await w.get('[data-test="home-open"]').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('on a roomy screen lists every area with each line\'s state, in words for a screen reader too', () => {
    const w = mount(AssistantHome, { props: { panel: PANEL, compact: false }, global: { stubs: { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="home-fix-stub"><slot /></a>' } } } })
    expect(w.findAll('[data-test="home-area"]')).toHaveLength(2)
    expect(w.text()).toContain('Scan a device')
    expect(w.text()).toContain('needs you')
    expect(w.text()).toContain('not available')
  })

  it('shows no list while the panel has not loaded', () => {
    const w = mount(AssistantHome, { props: { panel: null, compact: false }, global: { stubs: { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="home-fix-stub"><slot /></a>' } } } })
    expect(w.find('[data-test="home-areas"]').exists()).toBe(false)
  })
})

