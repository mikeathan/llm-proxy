import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../router'

const service = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../services/stacks/stacksService', () => ({ StacksService: service }))

import StacksSettings from '../../../components/settings/StacksSettings.vue'
import { getSettingsTabGroups } from '../../../domain/settings'

const summary = (id: string, title: string, on: number) => ({ id, title, purpose: `${title} purpose`, on, total: 4, stopped: 0, blocked: 0 })

async function show() {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/settings/stacks')
  const w = mount(StacksSettings, { global: { plugins: [router] } })
  await flushPromises()
  return { w, router }
}

describe('Settings · Stacks', () => {
  beforeEach(() => vi.clearAllMocks())

  it('is a Settings section, so a stack switched fully off can always be reached again', () => {
    expect(getSettingsTabGroups().flatMap((g) => g.sections)).toContain('stacks')
  })

  it('lists every stack with whether anything of it is on, and links to its modules', async () => {
    service.list.mockResolvedValue([summary('network', 'Network', 0), summary('agents', 'Agents', 2), summary('radio', 'Radio', 1)])
    const { w } = await show()
    expect(w.get('[data-test="stack-network"]').text()).toContain('Off: none of its 4 modules is on')
    expect(w.get('[data-test="stack-agents"]').text()).toContain('On: 2 of 4 modules')
    const links = w.findAll('[data-test^="stack-"] a').map((a) => a.attributes('href'))
    expect(links).toEqual(['/network/modules', '/agents/modules', '/radio/modules'])
  })

  it('keeps its explanation behind an (i), not in the page', async () => {
    service.list.mockResolvedValue([summary('network', 'Network', 0)])
    const { w } = await show()
    expect(w.find('[data-test="info-tip"]').exists()).toBe(true)
    expect(w.text()).not.toContain('has no menu entry')
  })

  it('says when the stacks could not be read', async () => {
    service.list.mockRejectedValue(new Error('down'))
    const { w } = await show()
    expect(w.get('[role="alert"]').text()).not.toBe('')
  })
})
