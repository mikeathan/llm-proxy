import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import CapabilityItems from '../../../../components/AgentIde/assistant/CapabilityItems.vue'
import { capabilityFixRoute } from '../../../../utils/capabilities'
import type { CapabilityItem } from '../../../../types/capabilities'

const stubs = { Icon: true, RouterLink: { props: ['to'], template: '<a data-test="capability-fix-link"><slot /></a>' } }

describe('CapabilityItems, a service line', () => {
  const ready: CapabilityItem = {
    label: 'Read jellyfin (HTTP source)', status: 'ready', detail: 'reads: counts, playing', try: 'What does jellyfin say about counts?',
    more: ['What does jellyfin say about playing?', 'Make a dashboard panel from jellyfin'],
  }

  it('offers each further sentence to put in the message box', async () => {
    const w = mount(CapabilityItems, { props: { items: [ready], workspaceId: 'ws' }, global: { stubs } })
    const more = w.findAll('[data-test="capability-more-use"]')
    expect(more.map((b) => b.text())).toEqual(ready.more)
    await more[1]!.trigger('click')
    expect(w.emitted('use')).toEqual([['Make a dashboard panel from jellyfin']])
  })

  it('offers no sentence on a line that is not ready, and links it to Agents · Tools', () => {
    const failing: CapabilityItem = { label: 'Ask files (MCP server)', status: 'needs_you', fix: 'Not working.', fix_to: 'agent_tools', more: ['x'] }
    const w = mount(CapabilityItems, { props: { items: [failing], workspaceId: 'ws' }, global: { stubs } })
    expect(w.find('[data-test="capability-more"]').exists()).toBe(false)
    expect(w.get('[data-test="capability-fix-link"]').text()).toBe('Open Agents · Tools')
    expect(capabilityFixRoute('agent_tools', 'ws')).toMatchObject({ params: { tab: 'tools' } })
  })
})
