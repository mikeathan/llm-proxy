const PHONE = 700
/** A phone, by its finger or its width: what it is given is less, and it shows no less for its size. */
export const isSmall = () => (globalThis.matchMedia?.('(pointer: coarse)').matches ?? false) || (globalThis.innerWidth ?? PHONE) < PHONE
