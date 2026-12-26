import type { LabClock } from './lab'
import type { PanelPiece } from './panels'

/** A widget's code as the server keeps it, named by its content: the same id is always the same code. */
export interface WidgetCode {
  id: string
  code: string
}

/** The colours a widget is given, by the names its builder was told (core/widgetsource), and whether the theme is light. */
export interface WidgetTheme {
  scheme: 'light' | 'dark'
  [colour: string]: string
}

/** What the widget frame may say to the page: it is there, how tall it is, something it wants kept for its next start, that something in it failed, what is wrong with how it looks, or (the Lab's) how far its time has got. Anything else is ignored. */
export type WidgetFrameMessage = { type: 'ready' } | { type: 'height'; height: number } | { type: 'memory'; text: string } | { type: 'error'; text: string; at: WidgetFault } | { type: 'look'; faults: WidgetLookFault[] } | { type: 'clock'; clock: LabClock }

/** What the frame can see is wrong with how a widget looks: words cut off, over each other, too small, or hard to tell from what is behind them. */
export type WidgetLookFault = 'cut' | 'overlap' | 'tiny' | 'faint' | 'narrow' | 'speck'

/** Where a widget failed, as the server is told when the owner asks for a fix: a kind of error the browser has, and the line of the widget's script (0 when not known). Never the error's words. */
export interface WidgetFault {
  name: string
  line: number
}

/** One reading as a widget gets it (ADR-0160): only what is drawn, by its kind. The builder is told these shapes (core/widgetsource). */
export type WidgetReading =
  | { missing: true }
  | (WidgetReadingValue & { old?: true })
type WidgetReadingValue =
  | { text: string; number: number | null; unit: string }
  | { text: string; ok: boolean }
  | { text: string }
  | { items: { label: string; value: string }[] }
  | { columns: string[]; rows: string[][]; numbers: (number | null)[][] | null }
  | { points: { x: string | number; y: number }[] }
  | { image: string }

/** A widget's readings by their names. */
export type WidgetReadings = Record<string, WidgetReading>

/** Whether this browser keeps a widget's frame closed: it does, it does not, or it could not be told. */
export type FrameVerdict = 'closed' | 'open' | 'unknown'

/** A widget build the assistant started, as the chat keeps it. */
export interface WidgetDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  build: string
  title: string
  request: string
  /** The saved widget it takes the place of, by its panel id, and that widget's title. */
  replaces?: string
  replaces_title?: string
  /** The widget it takes the place of has readings, so its save needs the passphrase whatever the new one has. */
  replaces_reads?: boolean
  /** The exact calls the widget would be given the answers of, and how often they are made. */
  readings?: PanelPiece[]
  every?: number
  added?: boolean
  /** What the owner asked to change last, and the build it was changed from, to go back to. */
  change?: string
  before?: string
}

/** A widget that is built, being built or that failed, and not added yet, as the server lists it: its card without the chat it was asked for in. */
export interface WidgetDraft extends Omit<WidgetDraftCard, 'key' | 'conversationId' | 'workspace_id' | 'added'> {
  at: string
  state: 'building' | 'ready' | 'failed'
}
