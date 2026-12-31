import { stage2d } from './flat/flat'
import { plot2d } from './flat/plot'

// The part of the frame's library for flat pictures (ADR-0203): the globals stage2d and plot2d. It needs nothing of the part that draws in depth.

Object.assign(globalThis, { stage2d, plot2d })
