import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import SourceRail from '../../../components/agents/SourceRail.vue'
import { ROUTE_NAMES } from '../../../types/routes'
import type { HttpSource } from '../../../types/panels'

const src = (name: string, category?: HttpSource['category'], over: Partial<HttpSource> = {}): HttpSource =>
  ({ name, url: `http://${name}`, host: name, enabled: true, auth_kind: 'none', has_secret: false, reads: [], tool: `source__${name}`, ...(category ? { category } : {}), ...over })

async function mountRail(sources: HttpSource[]) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/agents/:tab?', name: ROUTE_NAMES.agents, component: { template: '<div />' } }] })
  await router.push('/agents/tools?section=sources')
  await router.isReady()
  const w = mount(SourceRail, { props: { sources, selected: '', adding: false }, global: { plugins: [router], stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('SourceRail', () => {
  it('lists the sources under their category headings, in the fixed order', async () => {
    const w = await mountRail([src('pihole', 'network'), src('garmin', 'health', { panels_only: true }), src('misc')])
    expect(w.findAll('[data-test="source-group"]').map((g) => g.get('h3').text())).toEqual(['Health & fitness 1', 'Network & servers 1', 'Other 1'])
    expect(w.findAll('[data-test="source-rail-item"]').map((a) => a.text())).toEqual([
      expect.stringContaining('garmin'), expect.stringContaining('pihole'), expect.stringContaining('misc'),
    ])
    // A source kept for panels only says so on its line.
    expect(w.findAll('[data-test="source-rail-item"]')[0]!.text()).toContain('panels only')
  })

  it('shows no heading when every source is in one group', async () => {
    const w = await mountRail([src('a'), src('b')])
    expect(w.findAll('[data-test="source-rail-item"]')).toHaveLength(2)
    expect(w.findAll('[data-test="source-group"] h3')).toHaveLength(0)
  })
})
