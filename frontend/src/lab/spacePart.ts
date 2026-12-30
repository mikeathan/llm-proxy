import { space } from './space/space'

// The part of the frame's library with the worlds of space (ADR-0201). It is put among the effects, which run before it.

Object.assign((globalThis as unknown as { fx: object }).fx, { space })
