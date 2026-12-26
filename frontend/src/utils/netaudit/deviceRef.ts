import { toDevice, toDeviceFindings } from '../../router/routes'
import { HOST_DEVICE, deviceLabel } from './friendly'
import type { DeviceRef, NetworkDevice } from '../../types/netaudit'

/** The one id of a device: an address this computer holds itself is this computer, so its problems are never split over two devices. */
export const deviceId = (device: string, self: readonly string[]): string => (self.includes(device) ? HOST_DEVICE : device)

/**
 * A device as a page names it: the person's name for it with its address beside it, or the address alone. It links to the device's own row when
 * the inventory has one; this computer, a watched domain and an email address have no row, so they link to their problems instead.
 */
export function deviceRef(device: string, devices: readonly NetworkDevice[], names: Readonly<Record<string, string>>, self: readonly string[] = []): DeviceRef {
  const id = deviceId(device, self)
  if (id === HOST_DEVICE) return { id, label: deviceLabel(id), address: self[0] ?? '', to: toDeviceFindings(id) }
  const name = names[id]
  const known = devices.some((d) => d.ip === id)
  return { id, label: name || deviceLabel(id), address: name ? id : '', to: known ? toDevice(id) : toDeviceFindings(id) }
}
