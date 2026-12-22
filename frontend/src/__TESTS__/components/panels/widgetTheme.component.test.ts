import { afterEach, describe, expect, it } from 'vitest'
import { widgetTheme } from '../../../domain/widgets'

describe('widgetTheme', () => {
  afterEach(() => { document.body.innerHTML = '' })

  it('gives the design tokens under the names the builder was told, and the real colour behind the widget', () => {
    document.body.innerHTML = '<div style="background-color: rgb(9, 8, 7)"><p id="at" style="--text-primary: 1 2 3"></p></div>'
    const theme = widgetTheme(document.getElementById('at')!, 'light')
    expect(theme).toMatchObject({ scheme: 'light', text: 'rgb(1 2 3)', bg: 'rgb(9, 8, 7)' })
    expect(theme).not.toHaveProperty('muted')
  })
})
