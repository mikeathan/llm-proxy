import { computed, ref, watch, type Ref } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { useNearby } from '../netaudit/useNearby'
import { foundServices } from '../../domain/foundServices'
import type { NetworkDevice } from '../../types/netaudit'
import type { HttpSource } from '../../types/panels'

/**
 * The web services found on the network, for the first step of a new source. It reads the device list and Nearby once; Look again asks Nearby
 * for a fresh look (when Nearby is on) and reads both again when it ends, so new devices appear without a reload. While the Network stack is
 * off (or the reads fail) `available` is false and the screen shows nothing of it. The poll ends with its owner (useNearby).
 */
export function useFoundServices(sources: Ref<readonly HttpSource[]>) {
  const nearby = useNearby()
  const devices = ref<NetworkDevice[]>([])
  const loading = ref(true)
  const devicesRead = ref(false)

  async function loadDevices(): Promise<void> {
    try {
      const inv = await NetauditService.devices()
      devices.value = Array.isArray(inv?.devices) ? inv.devices : []
      devicesRead.value = true
    } catch {
      devices.value = []
    }
  }

  async function load(): Promise<void> {
    loading.value = true
    await Promise.all([loadDevices(), nearby.load()])
    loading.value = false
  }

  const looking = computed(() => nearby.busy.value || !!nearby.state.value?.running)
  // A look that ends may have heard new devices, and the device list learns them too: read it again then.
  watch(looking, (now, was) => { if (was && !now) void loadDevices() })

  const list = computed(() => foundServices(devices.value, nearby.state.value?.devices ?? [], sources.value))
  const available = computed(() => devicesRead.value || !!nearby.state.value)
  const nearbyOn = computed(() => !!nearby.state.value?.enabled)
  /** When the device list last learned open ports (the newest scan of any device), for the "from the last scan" line. */
  const scannedAt = computed(() => devices.value.map((d) => d.ports_scanned_at ?? '').filter(Boolean).sort().pop() ?? '')
  const heardAt = computed(() => nearby.state.value?.last_look ?? '')

  async function look(): Promise<void> {
    if (!nearbyOn.value) return void (await load())
    await nearby.check()
  }

  return { list, loading, available, looking, nearbyOn, scannedAt, heardAt, problem: nearby.error, load, look }
}
