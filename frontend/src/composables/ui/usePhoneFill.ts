import { ref } from 'vue'

// A page that needs a phone's whole screen (Around me's map) says so here, and the shell gives it the room: the bottom tabs step aside for a Menu button in
// the top strip, the page itself does not scroll, and the strip keeps a `place` for what the page still has to say up there. Module state, as in
// useHeaderSections: both ends are mounted far apart, and only one page is ever shown.
const filled = ref(false)
const place = ref<HTMLElement | null>(null)
/** A view that needs the room only at times says so while it does: the Lab, while an experiment is open. */
const wanted = ref(false)

export function usePhoneFill() {
  return { filled, place, wanted }
}
