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

/** What the widget frame may say to the page: it is there, how tall it is, or that something in it failed. Anything else is ignored. */
export type WidgetFrameMessage = { type: 'ready' } | { type: 'height'; height: number } | { type: 'error'; text: string }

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
  added?: boolean
}
