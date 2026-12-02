import { describe, expect, it } from 'vitest'
import { blankSourceForm, bodyOf, formOf } from '../../../composables/agents/useHttpSources'

describe('the source form body', () => {
  it('leaves out rows with no path and the key when none was typed (an empty box keeps the stored one)', () => {
    const f = { ...blankSourceForm(), name: ' pihole ', url: 'http://pi.hole/api', auth_kind: 'bearer' as const, fields: [{ label: 'Blocked', path: ' ads_blocked ', unit: '' }, { label: 'x', path: ' ' }] }
    expect(bodyOf(f)).toEqual({ name: 'pihole', about: '', url: 'http://pi.hole/api', auth_kind: 'bearer', fields: [{ label: 'Blocked', path: 'ads_blocked' }] })
    expect(bodyOf({ ...f, secret: 'k' }).secret).toBe('k')
  })

  it('sends a header name only for a named header, and no key for no sign-in', () => {
    const f = { ...blankSourceForm(), name: 'ha', url: 'http://ha/api', auth_header: 'X-Key', secret: 'k' }
    expect(bodyOf(f)).not.toHaveProperty('secret')
    expect(bodyOf(f)).not.toHaveProperty('auth_header')
    expect(bodyOf({ ...f, auth_kind: 'header' })).toMatchObject({ auth_header: 'X-Key', secret: 'k' })
  })

  it('a saved source opens with an empty key box', () => {
    const form = formOf({ name: 'ha', url: 'http://ha/api', host: 'ha', enabled: true, auth_kind: 'bearer', has_secret: true, fields: [], tool: 'source__ha' })
    expect(form.secret).toBe('')
  })
})
