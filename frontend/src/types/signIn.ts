import type { ChoiceOption } from './ui'

/** One column of a sign-in rows editor: the key of the row it edits, its words, and the box it is (text, a select, or a yes/no). */
export interface SignInColumn {
  key: string
  label: string
  kind?: 'text' | 'select' | 'check'
  options?: ChoiceOption[]
  placeholder?: string
  /** False shows the text in the body font (words, not code). */
  mono?: boolean
  /** The column's width in the wide layout, as a CSS grid track; minmax(0,1fr) when absent. */
  width?: string
}
