import type { WidgetLookFault } from '../types/widgets'

/** How tall a widget's frame may be: the height comes from code the owner did not write, so it is held between these. */
export const WIDGET_MIN_HEIGHT = 40
export const WIDGET_MAX_HEIGHT = 800
/** How tall the frame is while a widget starts, and stays for one that takes its height from the frame. */
export const WIDGET_START_HEIGHT = 320
/** A frame that loads again is started again once; again within this time, it is the widget leaving its page. */
export const WIDGET_RELOAD_MS = 5_000
/** How long a widget may take to show itself before the card says it did not start. */
export const WIDGET_START_MS = 10_000
export const WIDGET_ERROR_MAX = 200
/** No widget has this many lines: a line number above it is not one. */
export const WIDGET_LINES_MAX = 50_000
/** The most a widget may keep between visits, as text; the frame's own script holds the same number. */
export const WIDGET_MEMORY_MAX = 4096
/** How many widgets this browser keeps something for; the one that saved longest ago goes first. */
export const WIDGET_MEMORY_KEPT = 50
export const WIDGET_MEMORY_MS = 500
export const WIDGET_FORGET = 'Forget what it saved'
/** As much as the server takes of what the owner writes about a change. */
export const WIDGET_CHANGE_MAX = 600
export const WIDGET_CHANGE_IT = 'Change it'
export const WIDGET_CHANGE_LABEL = 'What should change?'
export const WIDGET_CHANGE_HINT = 'The model writes the whole widget again, which takes a few minutes. This version is kept until you leave it.'
export const WIDGET_CHANGE_BUILD = 'Build it again'
export const WIDGET_FIX = 'Fix it'
export const WIDGET_FIXING = 'fix the problem it reported'
/** The faults of a widget's look, in the order they are told; the server takes these names and no others (stacks/agents, lookFaults). */
export const WIDGET_LOOK_FAULTS: readonly WidgetLookFault[] = ['cut', 'overlap', 'tiny', 'faint', 'narrow', 'speck']
const LOOK_WORDS: Record<Exclude<WidgetLookFault, 'speck'>, string> = {
  cut: 'cut off at the side', overlap: 'drawn over other parts', tiny: 'too small to read', faint: 'hard to tell from the background', narrow: 'squeezed into a narrow column',
}
const WIDGET_SPECK = 'A drawing is only a speck in its corner.'
export const widgetLooks = (faults: readonly WidgetLookFault[]) => {
  const words = faults.flatMap((f) => (f === 'speck' ? [] : [LOOK_WORDS[f]]))
  const text = words.length ? `Some text is ${words.join(', ').replace(/, ([^,]*)$/, ' and $1')}.` : ''
  return [text, faults.includes('speck') ? WIDGET_SPECK : ''].filter(Boolean).join(' ')
}
export const WIDGET_FIX_LOOK = 'Fix how it looks'
export const WIDGET_FIXING_LOOK = 'fix how it looks'
export const WIDGET_BACK = 'Go back to the one before'
export const WIDGET_CHANGE_FAILED = 'The change was not started.'
export const widgetChanged = (what: string) => `Change: ${what}`

export const WIDGET_LOADING = 'Starting the widget'
export const WIDGET_LEFT = 'This widget tried to leave its page, so it was stopped.'
export const WIDGET_SILENT = 'This widget did not start.'
export const WIDGET_START_AGAIN = 'Start again'
export const WIDGET_UNREADABLE = 'The widget could not be read.'
export const WIDGET_CHANGE = 'Change'
export const WIDGET_TRY = 'Try it'
export const WIDGET_HIDE = 'Close it'
export const WIDGET_CHIP = 'widget'
export const WIDGETS_CHIP_LABEL = 'Widgets'
export const WIDGET_BUILD = 'Build a widget'
/** The start of the sentence Build a widget puts in the assistant's box; the owner finishes it. */
export const WIDGET_BUILD_PROMPT = 'Build a widget that '
export const WIDGET_CODE_SHOW = 'Show the code'
export const WIDGET_CODE_HIDE = 'Hide the code'
export const WIDGET_NOTE = 'Runs in a closed frame: no internet and none of your data.'
export const WIDGET_NOTE_READS = 'Runs in a closed frame: no internet, and only the readings listed for it. It cannot ask for others.'
/** How long the browser check waits for one of its pages. */
export const WIDGET_PROBE_MS = 3_000
export const WIDGET_WITHHELD = 'This browser cannot keep a widget fully closed, so it was not given your readings. Open this page in an up-to-date Chrome or Edge.'
export const WIDGET_ALLOW = 'Allow my readings in this browser'
export const WIDGET_ALLOW_RISK = 'A widget is code a model wrote. In this browser, one made to do harm could pass what it is given to someone else, hidden in a web address the browser looks up. Allow it only for readings you would not mind others seeing. It would be given:'
export const WIDGET_ALLOW_SCOPE = 'This counts for this widget in this browser only, and ends when the widget or its readings change.'
export const WIDGET_ALLOW_CONFIRM = 'Allow'
export const WIDGET_ALLOW_FAILED = 'The readings were not allowed.'
export const WIDGET_ALLOWED = 'You allowed this widget your readings, though this browser cannot keep it fully closed.'
export const WIDGET_ALLOW_STOP = 'Stop'
/** How many widgets a browser remembers as allowed; the oldest is forgotten first. */
export const WIDGET_ALLOW_KEPT = 50
export const WIDGET_UNCHECKED = 'This browser could not be checked, so the widget was not given your readings. Refresh to try again.'
export const WIDGET_DRAFT_READS = 'Once added, these calls are made on their own while it is on screen, and the widget is given what they answer and nothing else:'
export const WIDGET_SAMPLE = 'These are sample values made up by this page, not yours.'
export const WIDGET_SAMPLE_NEXT = 'Other sample values'
export const WIDGET_SAMPLE_SHOW = 'Show sample values'
export const WIDGET_FULL = 'Full screen'
export const WIDGET_FULL_LEAVE = 'Leave full screen'
export const WIDGET_TRY_READINGS = 'Try it with my readings'
export const WIDGET_TRY_READINGS_AGAIN = 'Read them again'
export const widgetReadingProblem = (title: string, problem: string) => `${title}: ${problem}`
export const WIDGET_SETTINGS_HINT = 'A widget may keep a little of what you do in it, in this browser only; the rest is gone when you leave the page. Deleting it takes its card off every board.'
/** What the frame says of what it runs. The Lab's experiments run in the same frame, and are not called widgets. */
export const FRAME_WORDS = {
  widget: { chip: WIDGET_CHIP, loading: WIDGET_LOADING, left: WIDGET_LEFT, silent: WIDGET_SILENT, problem: 'The widget reported a problem:' },
  experiment: {
    chip: 'experiment',
    loading: 'Starting the experiment',
    left: 'This experiment tried to leave its page, so it was stopped.',
    silent: 'This experiment did not start.',
    problem: 'The experiment reported a problem:',
  },
}
/** The start of the sentence the Change button puts in the assistant's box; the owner finishes it. */
export const widgetChangePrompt = (title: string, id: string) => `Change my "${title}" widget (panel id ${id}): `
export const BUILDER_IS_WIDGET = 'This is a widget: it has no pieces to edit. Use Change on the Panels page to ask the assistant for a new version.'
