import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ScanProfile } from '../../../types/netaudit'

const service = vi.hoisted(() => ({ scanProfiles: vi.fn(), setScanProfile: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: service }))

import ScanProfilesCard from '../../../components/netaudit/ScanProfilesCard.vue'
import { useNetauditViewMode } from '../../../composables/netaudit/useNetauditViewMode'

const list = (checks = true): ScanProfile[] => [
  { profile: 'discover', label: 'Find devices', purpose: 'Which addresses answer.', sends: 'One ping each.', on: true },
  { profile: 'checks', label: 'Safe checks', purpose: 'Weak settings.', sends: '13 reviewed scripts.', on: checks },
]

async function mountCard() {
  const w = mount(ScanProfilesCard)
  await flushPromises()
  return w
}

describe('ScanProfilesCard', () => {
  beforeEach(() => {
    service.scanProfiles.mockReset().mockResolvedValue(list())
    service.setScanProfile.mockReset()
    useNetauditViewMode().set('simple')
  })

  it('lists each scan type with a switch and what it is for, and what it sends only in Advanced', async () => {
    const w = await mountCard()
    expect(w.findAll('[role="switch"]')).toHaveLength(2)
    expect(w.text()).toContain('Weak settings.')
    expect(w.text()).not.toContain('13 reviewed scripts.')
    useNetauditViewMode().set('advanced')
    await flushPromises()
    expect(w.text()).toContain('13 reviewed scripts.')
  })

  it('switching one off sends the change and shows the list it answers with', async () => {
    service.setScanProfile.mockResolvedValue(list(false))
    const w = await mountCard()
    await w.get('[data-test="profile-checks"] [role="switch"]').setValue(false)
    await flushPromises()
    expect(service.setScanProfile).toHaveBeenCalledWith('checks', false)
    expect((w.get('[data-test="profile-checks"] [role="switch"]').element as HTMLInputElement).checked).toBe(false)
  })

  it('a passphrase dialog that was closed leaves the switch as it was and says nothing changed', async () => {
    service.scanProfiles.mockResolvedValue(list(false))
    service.setScanProfile.mockRejectedValue(Object.assign(new Error('reauth_required'), { status: 403 }))
    const w = await mountCard()
    await w.get('[data-test="profile-checks"] [role="switch"]').setValue(true)
    await flushPromises()
    expect((w.get('[data-test="profile-checks"] [role="switch"]').element as HTMLInputElement).checked).toBe(false)
    expect(w.find('[data-test="profiles-error"]').exists()).toBe(true)
  })
})
