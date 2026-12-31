// The flat stage of the Lab's frame (src/lab/flat/flat.ts, ADR-0203).

export type LabRange = readonly [number, number]
export type LabPoint2 = readonly [number, number]
/** What is in view: how the world of a page lies on its picture. */
export interface LabFlatView {
  /** The place of the picture in the canvas, in its pixels. */
  readonly box: { left: number; top: number; width: number; height: number }
  /** What is seen now, in the page's units. */
  readonly x: [number, number]
  readonly y: [number, number]
  readonly zoomed: boolean
  px(x: number): number
  py(y: number): number
  /** The place under a pixel. */
  at(px: number, py: number): [number, number]
}
export type LabFlatColors = 'heat' | 'waves' | 'cool' | 'green'
/** How a thing is drawn. Widths and sizes are pixels, lengths are the page's own units. */
export interface LabFlatStyle {
  color?: string
  fill?: string | boolean
  width?: number
  dash?: boolean | number[]
  alpha?: number
  /** Puts it in the legend, once. */
  name?: string
  close?: boolean
  size?: number
  /** How round the corners of a rect are, in the page's units. */
  round?: number
}
export interface LabFlatText { color?: string; size?: number; align?: 'left' | 'center' | 'right'; bold?: boolean; /** On a ground of its own, for words over a busy picture. */ back?: boolean }
export interface LabHeatOptions { cols?: number; rows?: number; x?: LabRange; y?: LabRange; colors?: LabFlatColors; range?: LabRange; name?: string; smooth?: boolean; alpha?: number }
export type LabHeatValues = ArrayLike<number> | ((x: number, y: number) => number)

/** What a page draws with, in its own units. */
export interface LabPen {
  line(points: readonly LabPoint2[], style?: LabFlatStyle): void
  curve(f: (x: number) => number, style?: LabFlatStyle): void
  circle(x: number, y: number, radius: number, style?: LabFlatStyle): void
  dot(x: number, y: number, style?: LabFlatStyle): void
  rect(x: number, y: number, width: number, height: number, style?: LabFlatStyle): void
  arrow(x1: number, y1: number, x2: number, y2: number, style?: LabFlatStyle): void
  text(words: unknown, x: number, y: number, style?: LabFlatText): void
  /** Words beside a place, which find room for themselves. */
  label(words: unknown, x: number, y: number, style?: LabFlatText): void
  heat(values: LabHeatValues, options?: LabHeatOptions): void
  /** Draws with 0,0 at a place, turned against the clock by an angle and made larger. */
  at(x: number, y: number, turn: number, scale: number, draw: () => void): void
  color(name: string): string
  readonly view: LabFlatView
  readonly ctx: CanvasRenderingContext2D
}

export interface LabFlatOptions {
  height?: number
  x?: LabRange
  y?: LabRange
  /** Lets a unit be of another length across than up: for a chart. */
  stretch?: boolean
  axes?: boolean | { x?: string; y?: string }
  grid?: boolean
  background?: string
  /** What the picture shows, for whoever cannot see it. */
  title?: string
  /** Whether it can be zoomed and shifted. */
  move?: boolean
}
export interface LabGripOptions { x: number; y: number; name?: string; color?: string; size?: number; within?: { x?: LabRange; y?: LabRange }; move?: (x: number, y: number) => void }
export interface LabGrip { x: number; y: number; hidden: boolean }
export interface LabFlatStage {
  canvas: HTMLCanvasElement
  readonly view: LabFlatView
  paused: boolean
  onFrame(step: (dt: number, time: number) => void): void
  onRestart(run: () => void): void
  /** What is drawn for each picture, from an empty one. */
  draw(paint: (pen: LabPen) => void): void
  drag(options: LabGripOptions): LabGrip
  onPress(run: (x: number, y: number) => void): void
  /** Shows another part of the world from now on. */
  show(x: LabRange, y: LabRange): void
  color(name: string): string
}

export type LabSeries = readonly string[] | Record<string, string>
export interface LabPlotOptions { height?: number; x?: string; y?: string; series?: LabSeries; window?: number; range?: LabRange; dots?: boolean; title?: string }
export interface LabPlot {
  /** One more point at x: a number, or one for each series by its name. */
  add(x: number, values: number | Record<string, number>): void
  /** Whole curves at once, in place of what was there. */
  set(curves: readonly LabPoint2[] | Record<string, readonly LabPoint2[]>): void
  clear(): void
}
/** Another page's units on the picture's: a, b, c, d, e, f as in a transform. */
export type LabTurn = readonly [number, number, number, number, number, number]
/** What the legend of a picture says. */
export interface LabLegendLine { name: string; color: string; shape: 'line' | 'fill' | 'dot'; dash?: boolean }
export interface LabLegendScale { name: string; colors: string; range: LabRange }
/** A place for words, in pixels. */
export interface LabSpot { x: number; y: number; width: number; height: number }
