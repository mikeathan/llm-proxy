import { ref, type Ref } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { ownerNamesByAddress } from '../../utils/netaudit/ownerNames'

/** How long the names are used before the inventory is read again, when a chat answer is next shown. */
const REFRESH_MS = 5 * 60_000

// One copy for every answer on screen: the inventory is read once, not per message.
const labels = ref<ReadonlyMap<string, string>>(new Map())
let readAt = 0
let reading: Promise<void> | null = null

async function read(): Promise<void> {
  try {
    const inventory = await NetauditService.devices()
    labels.value = ownerNamesByAddress(Array.isArray(inventory?.devices) ? inventory.devices : [])
  } catch {
    // No Network stack, or it could not be read: answers show addresses alone, as before.
    labels.value = new Map()
  } finally {
    readAt = Date.now()
    reading = null
  }
}

/**
 * The owner's names for their devices, by address, for the labels a chat answer shows beside an address (labelAddresses). On
 * screen only: nothing here reaches a model or a message, so the inventory's rule (a name is never in a prompt) holds. Read when
 * an answer is first shown and again after REFRESH_MS.
 */
export function useChatDeviceLabels(): { labels: Readonly<Ref<ReadonlyMap<string, string>>> } {
  if (!reading && Date.now() - readAt > REFRESH_MS) reading = read()
  return { labels }
}
