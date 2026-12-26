import { computed, provide, ref, watch, type InjectionKey, type Ref } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { isCheck } from '../../utils/netaudit/friendly'
import { DEVICE_DIRECTORY_INJECTION, useDeviceNames } from './useDeviceNames'
import { useNetworkAudit } from './useNetworkAudit'
import { useNetworkSnapshot } from './useNetworkSnapshot'
import type { NetworkDevice, ScanFinding } from '../../types/netaudit'

/** The open problems of the latest audit, for the parts of the overview; null until they have been read (or when they cannot be). */
export const OVERVIEW_PROBLEMS_INJECTION: InjectionKey<Ref<ScanFinding[] | null>> = Symbol('overviewProblems')

/** The devices of the network, for the reasons the overview gives; empty until they have been read. */
export const OVERVIEW_DEVICES_INJECTION: InjectionKey<Ref<NetworkDevice[]>> = Symbol('overviewDevices')

/**
 * Gives the parts of the overview the open problems and the devices' names, so a step can say which devices it is about and the count is the
 * one the Findings page shows. The overview is read every minute; the report is read again only when the overview says it changed.
 */
export function useOverviewProblems(): void {
  const { overview } = useNetworkSnapshot()
  const { audit } = useNetworkAudit()
  const directory = useDeviceNames()
  const problems = ref<ScanFinding[] | null>(null)
  const version = computed(() => {
    const f = overview.value?.findings
    return audit.value && f?.scanned ? `${audit.value.workspaceId}/${audit.value.automation}|${f.scanned_at}|${f.open}` : ''
  })
  watch(version, async (now) => {
    const a = audit.value
    if (!now || !a) return
    try {
      const report = await NetauditService.findings(a.workspaceId, a.automation)
      if (now === version.value) problems.value = report.findings.filter((f) => isCheck(f) && !f.accepted)
    } catch {
      problems.value = null
    }
  }, { immediate: true })
  // A new device is on the overview before it is in the names that were read when the card opened.
  watch(() => `${overview.value?.devices.known}|${overview.value?.devices.new}`, () => void directory.load(), { immediate: true })
  provide(OVERVIEW_PROBLEMS_INJECTION, problems)
  provide(OVERVIEW_DEVICES_INJECTION, directory.devices)
  provide(DEVICE_DIRECTORY_INJECTION, directory)
}
