import { watch } from 'vue'
import { useAuth } from './useAuth'

/**
 * Runs `load` again when the person goes from signed out to signed in. The shell reads its start-up data (models, workspaces,
 * stacks) once on mount; the app can mount on the sign-in page, where those reads get a 401, so without this the page
 * stays on its placeholder until a manual refresh. A first status read (unknown to signed in) is not a sign-in: the
 * mount-time load already covers it.
 */
export function useReloadOnSignIn(load: () => void): void {
  const { status } = useAuth()
  watch(
    () => status.value?.authenticated,
    (now, before) => {
      if (now === true && before === false) load()
    },
  )
}
