const PHONE = 700
/** A screen so wide is a computer's. A picture that stands narrow in a window there is no phone's: it was given less, and kept it when it was made large. */
const COMPUTER = 1000
/** A phone, by its finger or its width: what it is given is less, and it shows no less for its size. */
export const isSmall = () => (globalThis.matchMedia?.('(pointer: coarse)').matches ?? false) || ((globalThis.innerWidth ?? PHONE) < PHONE && (globalThis.screen?.width ?? 0) < COMPUTER)
