import { onActivated, onBeforeUnmount, onDeactivated, onMounted } from 'vue'
import { watchSpace } from '../../utils/ui/spaceKey'

/** Space plays and pauses while this is shown and `active` says so. */
export function useSpaceToPlay(toggle: () => void, active: () => boolean) {
  let stop: (() => void) | null = null
  let shown = true
  const watch = () => {
    shown = true
    stop ??= watchSpace(() => { if (shown && active()) toggle() })
  }
  const leave = () => {
    shown = false
    stop?.()
    stop = null
  }
  onMounted(watch)
  onActivated(watch)
  onDeactivated(leave)
  onBeforeUnmount(leave)
}
