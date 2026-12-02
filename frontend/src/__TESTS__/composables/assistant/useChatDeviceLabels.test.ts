import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'

const devices = vi.hoisted(() => vi.fn())
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: { devices } }))

import { useChatDeviceLabels } from '../../../composables/assistant/useChatDeviceLabels'

describe('useChatDeviceLabels', () => {
  it('reads the owner\'s names once for every answer, IPv4 and IPv6, and never a maker or an announced name', async () => {
    devices.mockResolvedValue({ devices: [
      { mac: 'a', ip: '192.168.50.125', ipv6: ['FE80::1'], name: 'Office NAS' },
      { mac: 'b', ip: '192.168.50.7', vendor: 'Apple', suggested_name: 'iPhone' },
    ] })
    const { labels } = useChatDeviceLabels()
    useChatDeviceLabels()
    await flushPromises()
    expect(devices).toHaveBeenCalledTimes(1)
    expect([...labels.value]).toEqual([['192.168.50.125', 'Office NAS'], ['fe80::1', 'Office NAS']])
  })
})
