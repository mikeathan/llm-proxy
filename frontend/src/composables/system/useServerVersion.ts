import { readonly, ref } from 'vue'
import { AdminApiService } from '../../services/admin/adminService'

// Which build of the server this tab was loaded with. The first answer is asked for as the app starts and after sign-in (App.vue), so it is the build the tab's own scripts
// came from; a later answer that differs means the server was replaced under the tab, which still runs the old scripts.

const version = ref<string | null>(null)
const stale = ref(false)
let loaded: string | null = null

async function check(): Promise<void> {
  try {
    const now = await AdminApiService.fetchVersion()
    const build = [now.version, now.commit, now.build_date].join(' ')
    if (loaded === null) {
      loaded = build
      version.value = now.version ?? null
    } else stale.value = build !== loaded
  } catch {
    // No answer says nothing about the build.
  }
}

export function resetServerVersion(): void {
  loaded = null
  version.value = null
  stale.value = false
}

export const useServerVersion = () => ({ version: readonly(version), stale: readonly(stale), check })
