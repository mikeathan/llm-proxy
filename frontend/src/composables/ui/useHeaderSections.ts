import { ref } from "vue"

// A workspace page's section links (Files, Assistant, Memory, ...) sit in the app header's strip on a wide screen,
// so the page is one bar high instead of two (audit 2026-11-26, N8). The header owns the place (`target`);
// the page's WorkspaceHeader moves its links there and says so (`occupied`), which turns the breadcrumb, now
// said twice, into screen-reader text. Module state because both ends are mounted far apart and only one set of
// links is ever live.
const target = ref<HTMLElement | null>(null)
const occupied = ref(false)

export function useHeaderSections() {
  return { target, occupied }
}
