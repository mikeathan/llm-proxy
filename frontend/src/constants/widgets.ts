/** How tall a widget's frame may be: the height comes from code the owner did not write, so it is held between these. */
export const WIDGET_MIN_HEIGHT = 40
export const WIDGET_MAX_HEIGHT = 800
/** How long a widget may take to show itself before the card says it did not start. */
export const WIDGET_START_MS = 10_000
export const WIDGET_ERROR_MAX = 200

export const WIDGET_LOADING = 'Starting the widget'
export const WIDGET_LEFT = 'This widget tried to leave its page, so it was stopped.'
export const WIDGET_SILENT = 'This widget did not start.'
export const WIDGET_START_AGAIN = 'Start again'
export const WIDGET_UNREADABLE = 'The widget could not be read.'
export const WIDGET_CHANGE = 'Change'
export const WIDGET_TRY = 'Try it'
export const WIDGET_HIDE = 'Close it'
export const WIDGET_CHIP = 'widget'
export const WIDGET_NOTE = 'Runs in a closed frame: no internet and none of your data.'
export const WIDGET_SETTINGS_HINT = 'What you type in a widget is gone when the page reloads. Deleting it takes its card off every board.'
export const widgetProblem = (text: string) => `The widget reported a problem: ${text}`
/** The start of the sentence the Change button puts in the assistant's box; the owner finishes it. */
export const widgetChangePrompt = (title: string, id: string) => `Change my "${title}" widget (panel id ${id}): `
export const BUILDER_IS_WIDGET = 'This is a widget: it has no pieces to edit. Use Change on the Panels page to ask the assistant for a new version.'
