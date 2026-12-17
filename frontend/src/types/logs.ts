import type { LOG_LEVELS } from '../constants/api'

/** A log severity the app's logger writes. */
export type LogLevel = (typeof LOG_LEVELS)[number]
