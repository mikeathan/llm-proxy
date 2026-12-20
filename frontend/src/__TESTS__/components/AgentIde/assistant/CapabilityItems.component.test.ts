import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import CapabilityItems from '../../../../components/AgentIde/assistant/CapabilityItems.vue'
import { capabilityFixRoute } from '../../../../utils/capabilities'
import type { CapabilityItem } from '../../../../types/capabilities'

const stubs = { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="capability-fix-link"><slot /></a>' } }

describe('CapabilityItems, a service line', () => {
  const ready: CapabilityItem = {
    label: 'Read jellyfin (HTTP source)', status: 'ready', detail: 'reads: counts, playing', try: 'What does jellyfin say about counts?',
    more: [{ say: 'What does jellyfin say about playing?' }, { say: 'Make a dashboard panel from jellyfin' }],
  }

  it('starts folded, and opens to offer each further sentence and the detail', async () => {
    const w = mount(CapabilityItems, { props: { items: [ready], workspaceId: 'ws' }, global: { stubs } })
    const toggle = w.get('[data-test="capability-expand"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('2 more')
    expect(w.find('[data-test="capability-more"]').exists()).toBe(false)
    expect(w.text()).not.toContain('reads: counts')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(w.text()).toContain('reads: counts')
    const more = w.findAll('[data-test="capability-more-use"]')
    expect(more.map((b) => b.text())).toEqual(ready.more!.map((m) => m.say))
    await more[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Make a dashboard panel from jellyfin']])
  })

  it('shows everything at once while a search is on', () => {
    const w = mount(CapabilityItems, { props: { items: [ready], workspaceId: 'ws', expanded: true }, global: { stubs } })
    expect(w.findAll('[data-test="capability-more-use"]')).toHaveLength(2)
    expect(w.find('[data-test="capability-expand"]').exists()).toBe(false)
  })

  it('has no toggle on a line with nothing more to show', () => {
    const plain: CapabilityItem = { label: 'Remind me at a time', status: 'ready', try: 'Remind me in 10 minutes to ' }
    const w = mount(CapabilityItems, { props: { items: [plain], workspaceId: 'ws' }, global: { stubs } })
    expect(w.find('[data-test="capability-expand"]').exists()).toBe(false)
  })

  it('offers no sentence on a line that is not ready, and links it to Agents · Tools', () => {
    const failing: CapabilityItem = { label: 'Ask files (MCP server)', status: 'needs_you', fix: 'Not working.', fix_to: 'agent_tools', more: [{ say: 'x' }] }
    const w = mount(CapabilityItems, { props: { items: [failing], workspaceId: 'ws' }, global: { stubs } })
    expect(w.find('[data-test="capability-more"]').exists()).toBe(false)
    expect(w.get('[data-test="capability-fix-link"]').text()).toBe('Open Agents · Tools')
    expect(capabilityFixRoute('agent_tools', 'ws')).toMatchObject({ params: { tab: 'tools' } })
  })
})

describe('CapabilityItems, a draft tool line', () => {
  const script: CapabilityItem = {
    label: 'Reshape or compute with a script', status: 'ready', tool: 'propose_script_source', try: 'Build a script that ',
    more: [{ say: 'Build a script that ranks the 5 largest items in jellyfin and shows them as a list' }],
  }
  const read: CapabilityItem = { label: 'Weather', status: 'ready', tool: 'weather', try: 'What is the weather like?' }

  it('sends the draft tool with the sentence, for the line and for each further sentence', async () => {
    const w = mount(CapabilityItems, { props: { items: [script], workspaceId: 'ws', expanded: true }, global: { stubs } })
    await w.get('[data-test="capability-use"]').trigger('click')
    await w.get('[data-test="capability-more-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([
      ['Build a script that ', 'propose_script_source'],
      ['Build a script that ranks the 5 largest items in jellyfin and shows them as a list', 'propose_script_source'],
    ])
  })

  it('sends no tool for a line that is not a draft', async () => {
    const w = mount(CapabilityItems, { props: { items: [read], workspaceId: 'ws' }, global: { stubs } })
    await w.get('[data-test="capability-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['What is the weather like?']])
  })
})

describe('CapabilityItems, a line with data suggestions', () => {
  const scan: CapabilityItem = {
    label: 'Scan a device or address', status: 'ready', try: 'Scan my network for devices',
    more: [{ say: 'Scan 192.168.50.31', note: 'Doorbell · first seen Wed' }],
  }

  it('sends the sentence only, and shows the note beside it', async () => {
    const w = mount(CapabilityItems, { props: { items: [scan], workspaceId: 'ws', expanded: true }, global: { stubs } })
    expect(w.get('[data-test="capability-more-note"]').text()).toBe('Doorbell · first seen Wed')
    await w.get('[data-test="capability-more-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([['Scan 192.168.50.31']])
  })
})

describe('CapabilityItems, quiet (the home)', () => {
  const items: CapabilityItem[] = [
    { label: 'Scan a device or address', status: 'ready', try: 'Scan my network for devices' },
    { label: 'Look in a folder you granted', status: 'needs_you', fix: 'Grant a folder.', fix_to: 'workspace_grants' },
    { label: 'Deep check one device', status: 'off', fix: 'Not available in this chat.' },
  ]

  it('drops a ready line\'s sentence and status, keeps a waiting line\'s, and folds the off lines into one row', () => {
    const w = mount(CapabilityItems, { props: { items, workspaceId: 'ws', quiet: true }, global: { stubs } })
    expect(w.find('[data-test="capability-try"]').exists()).toBe(false)
    expect(w.findAll('[data-test="capability-item"]')).toHaveLength(2)
    expect(w.text()).toContain('Needs you')
    expect(w.text()).not.toContain('Ready')
    expect(w.get('[data-test="capability-off"]').text()).toBe('1 more is off · Deep check one device')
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
  const many = (n: number) => Array.from({ length: n }, (_, i) => ({ say: `Build a script that does thing ${i + 1}` }))
  const scriptLine = (n: number): CapabilityItem => ({
    label: 'Reshape or compute with a script', tool: 'propose_script_source', status: 'ready', try: 'Build a script that ', more: many(n),
    sources: [
      { name: 'pihole', kind: 'http', say: 'Build a script over the summary read of pihole that ' },
      { name: 'nodeherder', kind: 'mcp', say: 'Build a script over the devices read of nodeherder that ' },
    ],
  })
  const open = async (item: CapabilityItem) => {
    const w = mount(CapabilityItems, { props: { items: [item], workspaceId: 'ws' }, global: { stubs } })
    await w.get('[data-test="capability-expand"]').trigger('click')
    return w
  }

  it('shows each source as a chip with its kind, and a tap fills the message box with the sentence to finish', async () => {
    const w = await open(scriptLine(3))
    const chips = w.findAll('[data-test="capability-source"]')
    expect(chips.map((c) => c.text())).toEqual(['pihole HTTP', 'nodeherder MCP'])
    await chips[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a script over the devices read of nodeherder that ', 'propose_script_source']])
  })

  it('keeps the chips out of sight until the line is opened, so the sheet stays calm', () => {
    const w = mount(CapabilityItems, { props: { items: [scriptLine(3)], workspaceId: 'ws' }, global: { stubs } })
    expect(w.find('[data-test="capability-source"]').exists()).toBe(false)
  })

  it('says the line\'s own sentence once and shows each idea as a bullet with only what follows it; a tap still sends the whole sentence', async () => {
    const w = await open(scriptLine(6))
    expect(w.get('[data-test="capability-more-lead"]').text()).toBe('Build a script that…')
    const bullets = w.findAll('[data-test="capability-more-use"]')
    expect(bullets).toHaveLength(6)
    expect(bullets[0]!.text()).toBe('does thing 1')
    await bullets[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Build a script that does thing 2', 'propose_script_source']])
    expect(w.find('[data-test="capability-more-fold"]').exists()).toBe(false)
  })

  it('shows a whole sentence when the ideas do not all start with the line\'s own', async () => {
    const item: CapabilityItem = { label: 'x', status: 'ready', try: 'Make a ', more: [{ say: 'Make a panel' }, { say: 'Scan 10.0.0.1' }] }
    const w = await open(item)
    expect(w.find('[data-test="capability-more-lead"]').exists()).toBe(false)
    expect(w.findAll('[data-test="capability-more-use"]').map((b) => b.text())).toEqual(['Make a panel', 'Scan 10.0.0.1'])
  })

  it('shows the limit note once under the list, and the notice with its link without opening the line', async () => {
    const item: CapabilityItem = { ...scriptLine(4), note: 'Reshapes one source only.', notice: 'nodeherder (MCP) needs a saved read to build over: save one under Agents, Tools.', fix_to: 'agent_tools' }
    const closed = mount(CapabilityItems, { props: { items: [item], workspaceId: 'ws' }, global: { stubs } })
    expect(closed.get('[data-test="capability-notice"]').text()).toContain('nodeherder (MCP) needs a saved read')
    expect(closed.find('[data-test="capability-fix-link"]').exists()).toBe(true)
    expect(closed.find('[data-test="capability-note"]').exists()).toBe(false)
    const w = await open(item)
    expect(w.findAll('[data-test="capability-note"]')).toHaveLength(1)
    expect(w.get('[data-test="capability-note"]').text()).toBe('Reshapes one source only.')
  })

  it('shows every idea at once while a search is on', () => {
    const w = mount(CapabilityItems, { props: { items: [scriptLine(6)], workspaceId: 'ws', expanded: true }, global: { stubs } })
    expect(w.findAll('[data-test="capability-more-use"]')).toHaveLength(6)
  })
})
