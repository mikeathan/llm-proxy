import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import CapabilityItems from '../../../../components/AgentIde/assistant/CapabilityItems.vue'
import { capabilityFixRoute } from '../../../../utils/capabilities'
import type { CapabilityItem } from '../../../../types/capabilities'

const stubs = { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="capability-fix-link"><slot /></a>' } }

const mountItems = (items: CapabilityItem[], expanded = false) => mount(CapabilityItems, { props: { items, workspaceId: 'ws', expanded }, global: { stubs } })
const said = (w: ReturnType<typeof mountItems>) => w.findAll('[data-test="capability-use"]').map((b) => b.text())

describe('CapabilityItems, a ready line', () => {
  const ready: CapabilityItem = {
    label: 'Read jellyfin (HTTP source)', status: 'ready', detail: 'reads: counts, playing', try: 'What does jellyfin say about counts?',
    more: [{ say: 'What does jellyfin say about playing?' }, { say: 'What does jellyfin say about sizes?' }, { say: 'Make a dashboard panel from jellyfin' }],
  }

  it('shows its first sentences at once, and the rest with the detail behind one toggle', async () => {
    const w = mountItems([ready])
    expect(said(w)).toEqual([ready.try, ready.more![0]!.say, ready.more![1]!.say])
    expect(w.text()).not.toContain('reads: counts')
    const toggle = w.get('[data-test="capability-expand"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toBe('1 more')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.text()).toBe('Show less')
    expect(w.text()).toContain('reads: counts')
    await w.findAll('[data-test="capability-use"]')[3]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Make a dashboard panel from jellyfin']])
  })

  it('says nothing about being ready, since every line without a mark is', () => {
    expect(mountItems([ready]).text()).not.toMatch(/Ready|Says/)
  })

  it('shows everything at once while a search is on', () => {
    const w = mountItems([ready], true)
    expect(said(w)).toHaveLength(4)
    expect(w.find('[data-test="capability-expand"]').exists()).toBe(false)
  })

  it('has no toggle on a line with nothing more to show, and marks a sentence the owner has to finish', async () => {
    const w = mountItems([{ label: 'Remind me at a time', status: 'ready', try: 'Remind me in 10 minutes to ' }])
    expect(w.find('[data-test="capability-expand"]').exists()).toBe(false)
    expect(said(w)).toEqual(['Remind me in 10 minutes to…'])
    await w.get('[data-test="capability-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['Remind me in 10 minutes to ']])
  })

  it('offers no sentence on a line that is not ready, and links it to Agents · Tools', () => {
    const w = mountItems([{ label: 'Ask files (MCP server)', status: 'needs_you', fix: 'Not working.', fix_to: 'agent_tools', more: [{ say: 'x' }] }])
    expect(said(w)).toEqual([])
    expect(w.text()).toContain('Needs you')
    expect(w.get('[data-test="capability-fix-link"]').text()).toBe('Open Agents · Tools')
    expect(capabilityFixRoute('agent_tools', 'ws')).toMatchObject({ params: { tab: 'tools' } })
  })

  it('sends a draft tool with each of its sentences, and no tool for another line', async () => {
    const script: CapabilityItem = { label: 'Script', status: 'ready', tool: 'propose_script_source', try: 'Build a script that ', more: [{ say: 'Build a script that ranks things' }] }
    const w = mountItems([script, { label: 'Weather', status: 'ready', tool: 'weather', try: 'Will it rain?' }])
    for (const b of w.findAll('[data-test="capability-use"]')) await b.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a script that ', 'propose_script_source'], ['Build a script that ranks things', 'propose_script_source'], ['Will it rain?']])
  })

  it('sends the sentence only, and shows the note beside it', async () => {
    const w = mountItems([{ label: 'Scan', status: 'ready', try: 'Scan my network', more: [{ say: 'Scan 192.168.50.31', note: 'Doorbell · first seen Wed' }] }])
    expect(w.get('[data-test="capability-use-note"]').text()).toBe('Doorbell · first seen Wed')
    await w.findAll('[data-test="capability-use"]')[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Scan 192.168.50.31']])
  })
})

describe('CapabilityItems, lines that cannot be used here', () => {
  const items: CapabilityItem[] = [
    { label: 'Scan a device', status: 'ready', try: 'Scan my network' },
    { label: 'Deep check one device', status: 'off', fix: 'Switch it on in the audit settings.', fix_to: 'scan_profiles' },
  ]

  it('folds them under the last line, each with what to do and where', () => {
    const w = mountItems(items)
    expect(w.findAll('[data-test="capability-item"]')).toHaveLength(1)
    const off = w.get('[data-test="capability-off"]')
    expect(off.get('summary').text()).toBe('1 not available here')
    expect(off.text()).toContain('Deep check one device')
    expect(off.find('[data-test="capability-off-link"]').exists()).toBe(true)
  })

  it('lists them like any other while a search is on, so what was searched for is seen', () => {
    expect(mountItems(items, true).findAll('[data-test="capability-item"]')).toHaveLength(2)
  })
})

describe('CapabilityItems, lines that wait on one step', () => {
  const fix = 'Turn on the Agent network access switch.'
  const items: CapabilityItem[] = [
    { label: 'Scan a device', status: 'needs_you', fix, fix_to: 'guardrails' },
    { label: 'Start my network audit', status: 'needs_you', fix, fix_to: 'guardrails' },
    { label: 'Search the web', status: 'needs_you', fix: 'Add a provider.', fix_to: 'search' },
  ]

  it('says the shared step once and points the repeats back to it', () => {
    const w = mount(CapabilityItems, { props: { items, workspaceId: 'ws' }, global: { stubs } })
    expect(w.text().split(fix).length - 1).toBe(1)
    expect(w.findAll('[data-test="capability-fix-link"]')).toHaveLength(2)
    expect(w.get('[data-test="capability-same-fix"]').text()).toBe('Same step as “Scan a device”.')
  })

  it('sends a workspace override to the workspace settings, not the app-wide page', () => {
    expect(capabilityFixRoute('workspace_guardrails', 'ws')).toEqual(capabilityFixRoute('workspace_grants', 'ws'))
  })
})

describe('CapabilityItems, the script line names its sources', () => {
  const line: CapabilityItem = {
    label: 'Reshape or compute with a script', tool: 'propose_script_source', status: 'ready', try: 'Build a script that ',
    more: Array.from({ length: 5 }, (_, i) => ({ say: `Build a script that does thing ${i + 1}` })), note: 'Reshapes one source only.',
    notice: 'nodeherder (MCP) needs a saved read.', fix_to: 'agent_tools',
    sources: [
      { name: 'pihole', kind: 'http', say: 'Build a script over the summary read of pihole that ' },
      { name: 'nodeherder', kind: 'mcp', say: 'Build a script over the devices read of nodeherder that ' },
    ],
  }

  it('says its own words once, then only what follows them; a tap still sends the whole sentence', async () => {
    const w = mountItems([line])
    expect(said(w)).toEqual(['Build a script that…', 'does thing 1', 'does thing 2'])
    await w.findAll('[data-test="capability-use"]')[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a script that does thing 1', 'propose_script_source']])
  })

  it('shows a whole sentence when the others do not all start with the line\'s own', () => {
    expect(said(mountItems([{ label: 'x', status: 'ready', try: 'Make a ', more: [{ say: 'Make a panel' }, { say: 'Scan 10.0.0.1' }] }]))).toEqual(['Make a…', 'Make a panel', 'Scan 10.0.0.1'])
  })

  it('keeps its sources and limit out of sight until it is opened, but always says what is still to set up', async () => {
    const w = mountItems([line])
    expect(w.find('[data-test="capability-source"]').exists()).toBe(false)
    expect(w.find('[data-test="capability-note"]').exists()).toBe(false)
    expect(w.get('[data-test="capability-notice"]').text()).toContain('needs a saved read')
    expect(w.find('[data-test="capability-fix-link"]').exists()).toBe(true)
    await w.get('[data-test="capability-expand"]').trigger('click')
    const chips = w.findAll('[data-test="capability-source"]')
    expect(chips.map((c) => c.text())).toEqual(['pihole HTTP', 'nodeherder MCP'])
    expect(w.get('[data-test="capability-note"]').text()).toBe('Reshapes one source only.')
    await chips[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a script over the devices read of nodeherder that ', 'propose_script_source']])
  })
})
