import { computed, type Ref } from 'vue'
import { useDeviceLookups } from './useDeviceLookups'
import { useRouterConnections } from './useRouterConnections'
import { trafficDevices } from '../../utils/netaudit/places'
import type { NetworkDevice } from '../../types/netaudit'

/** The addresses the Traffic card has a page for, so a device's row links there only when there is something to see. */
export function useTrafficAddresses(inventory: Readonly<Ref<readonly NetworkDevice[]>>) {
  const router = useRouterConnections()
  const lookups = useDeviceLookups()
  const addresses = computed(() => new Set(
    trafficDevices({ host: null, router: router.state.value?.last ?? null, inventory: [...inventory.value], lookups: lookups.devices.value }).map((d) => d.address),
  ))
  const load = async (): Promise<void> => { await Promise.all([router.load(), lookups.load()]) }
  return { addresses, load }
}
