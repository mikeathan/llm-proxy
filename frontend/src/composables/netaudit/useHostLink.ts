import { computed, inject, type ComputedRef } from 'vue'
import { routeLocationKey } from 'vue-router'

/**
 * The device a link names (`?host=`, an IPv4 or hardware address; `toDevice` and `toDeviceTraffic`), or "" when none does. Read without the
 * warning `useRoute` gives where no router is installed (a card mounted alone).
 */
export function useHostLink(): ComputedRef<string> {
  const route = inject(routeLocationKey, null)
  return computed(() => (typeof route?.query.host === 'string' ? route.query.host : ''))
}
