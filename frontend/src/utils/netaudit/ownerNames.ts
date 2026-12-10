import type { NetworkDevice } from '../../types/netaudit'

// Split from devices.ts: the chat (first-load code) needs only this, and devices.ts imports the Network wording tables.

/**
 * The owner's own names, by every address the device holds (IPv4, and IPv6 in lower case), for the labels the chat adds on
 * screen. Only a name the owner typed: a maker or a name the device announced is not the owner's word for it.
 */
export function ownerNamesByAddress(devices: readonly NetworkDevice[]): Map<string, string> {
  const names = new Map<string, string>()
  for (const d of devices) {
    const name = d.name?.trim()
    if (!name) continue
    if (d.ip) names.set(d.ip, name)
    for (const a of d.ipv6 ?? []) names.set(a.toLowerCase(), name)
  }
  return names
}
