import { computed, ref, type InjectionKey } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { namesByAddress } from '../../utils/netaudit/devices'
import { deviceRef } from '../../utils/netaudit/deviceRef'
import type { DeviceDirectory, DeviceRef, NetworkDevice } from '../../types/netaudit'

/** A card that shows findings provides this, so every list inside it names and links a device the same way. */
export const DEVICE_DIRECTORY_INJECTION: InjectionKey<DeviceDirectory> = Symbol('deviceDirectory')

/**
 * What the person calls each device, by address, so a finding that names an address can say "Pixel 8 · 192.168.50.10". The names only
 * add to a line, so a failure to read them leaves none and the screen shows addresses, as it did before.
 */
export function useDeviceNames() {
  const devices = ref<NetworkDevice[]>([])
  /** The addresses this computer holds itself. */
  const self = ref<string[]>([])
  async function load(): Promise<void> {
    try {
      const inventory = await NetauditService.devices()
      devices.value = Array.isArray(inventory?.devices) ? inventory.devices : []
      self.value = Array.isArray(inventory?.self) ? inventory.self : []
    } catch {
      devices.value = []
      self.value = []
    }
  }
  /** The device that holds this IPv4 address, or none (an address of the internet, or of a device the inventory has not seen). */
  function deviceAt(address: string): NetworkDevice | undefined {
    return devices.value.find((d) => d.ip === address)
  }
  /** The device with this hardware address, or none. */
  function deviceByMac(mac: string): NetworkDevice | undefined {
    return devices.value.find((d) => d.mac.toLowerCase() === mac.toLowerCase())
  }
  const names = computed(() => namesByAddress(devices.value))
  /** How to name and link the device a finding, a change or a flow is about. */
  const refOf = (device: string): DeviceRef => deviceRef(device, devices.value, names.value, self.value)
  return { devices, self, names, refOf, deviceAt, deviceByMac, load }
}
