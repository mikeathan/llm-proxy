import { describe, expect, it } from 'vitest'
import { capabilityFixRoute, CAPABILITY_FIX_LABEL } from '../../utils/capabilities'
import { ROUTE_NAMES } from '../../types/routes'

describe('capabilityFixRoute', () => {
  it('sends each kind of fix to the screen where it is made', () => {
    expect(capabilityFixRoute('workspace_grants', 'ws')).toMatchObject({ params: { ws: 'ws' } })
    expect(capabilityFixRoute('scan_ranges', 'ws')).toMatchObject({ name: ROUTE_NAMES.network, query: { group: 'scanning' } })
    expect(capabilityFixRoute('scan_profiles', 'ws')).toEqual(capabilityFixRoute('scan_ranges', 'ws'))
    const tab = (to: Parameters<typeof capabilityFixRoute>[0]) => capabilityFixRoute(to, 'ws')
    expect(tab('guardrails')).toMatchObject({ params: { section: 'guardrails' } })
    expect(tab('search')).toMatchObject({ params: { section: 'search' } })
    expect(tab('security')).toMatchObject({ params: { section: 'security' } })
  })

  it('has words for every kind', () => {
    for (const label of Object.values(CAPABILITY_FIX_LABEL)) expect(label.length).toBeGreaterThan(3)
  })
})
