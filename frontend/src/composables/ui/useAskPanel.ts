import { ref } from "vue"

// Whether the ask panel (the assistant beside any page) is open. One module-level
// flag: the header's Ask field opens it and the panel itself closes it, and neither
// owns the other.
const open = ref(false)

// A sentence a page asks the panel to put in the message box (a card's "Fix" button). The panel takes it once, when it is open and its
// chat is there, and clears it; the owner reads it and presses send, as with a capability line.
const pending = ref("")

export function useAskPanel() {
  return {
    open,
    pending,
    show: () => (open.value = true),
    hide: () => (open.value = false),
    toggle: () => (open.value = !open.value),
    /** Open the panel with this sentence waiting in the message box. */
    ask: (text: string) => {
      pending.value = text
      open.value = true
    },
  }
}
