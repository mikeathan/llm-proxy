import { ref } from "vue"

// On a wide screen the Assistant page's chats live in the app's own sidebar, under the menu (ADR-0168). The sidebar owns the two places
// (`newChat`, `chats`) and says when it is a narrow rail; the chat owns what goes in them and moves it there. Module state because both ends are
// mounted far apart and only one chat is ever live (see useHeaderSections, the same idea for the header strip).
const newChat = ref<HTMLElement | null>(null)
const chats = ref<HTMLElement | null>(null)
const rail = ref(false)

export function useSidebarChats() {
  return { newChat, chats, rail }
}
