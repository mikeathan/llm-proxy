// What the frame of an experiment and the page say to each other beyond its time (ADR-0200): its inputs, its description and its picture.

export type LabInputKind = 'slider' | 'choice' | 'switch' | 'button'

/** One input of an experiment, as its frame tells of it. The page lays it out; the words and the numbers are the experiment's. */
export interface LabInput {
  id: string
  kind: LabInputKind
  label: string
  /** A number, one of `options`, or yes or no; none for a button. */
  value?: number | string | boolean
  /** What it was at first. */
  start?: number | string | boolean
  min?: number
  max?: number
  step?: number
  unit?: string
  options?: string[]
}

/** A canvas of a stage, and how it is drawn at once (src/lab/stage/picture.ts). The parts of the library are built apart, so they share it on the global. */
export interface LabOfferedPicture { canvas: HTMLCanvasElement; draw: () => boolean }
export interface LabPictureHost { labPictures?: LabOfferedPicture[] }

/** What an experiment may say to the page of itself: its inputs, the words it says of itself, its picture. A picture comes only as the answer to a number the page asked with; it is '' where there is none. */
export type LabFrameMessage = { type: 'inputs'; inputs: LabInput[] } | { type: 'notes'; notes: string[] } | { type: 'figures'; lines: string[] } | { type: 'picture'; ask: number; url: string } | { type: 'camera' } | { type: 'marks' }

/** What the page says to an experiment: an input was moved, all go back to their start, how much room its picture has, or a wish for its picture. */
export type LabPageMessage =
  | { type: 'lab-input'; id: string; value?: number | string | boolean }
  | { type: 'lab-inputs-reset' }
  | { type: 'lab-camera'; follow: boolean }
  | { type: 'lab-marks'; show: boolean }
  | { type: 'lab-room'; height: number | null; most?: number; grow?: boolean; wide?: boolean }
  | { type: 'lab-picture'; ask: number; width: number }

/** What a page of the Lab writes for an input (src/lab/page/inputs.ts). */
export interface LabInputOptions { value?: number | string | boolean; min?: number; max?: number; step?: number; unit?: string; options?: string[] }
export type LabInputRun = (value: never) => void
export interface LabInputHandle { value: number | string | boolean | undefined }
