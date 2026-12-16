import { describe, expect, it } from 'vitest'
import { blankStep, moveStep, plainResults, secretHosts, secretInputKind, secretsMoved, stepProblems } from '../../domain/signInSteps'
import type { SourceSignIn } from '../../types/panels'

const signIn = (): SourceSignIn => ({
  secrets: ['email', 'password'],
  values: [{ name: 'region', value: 'eu1', choices: ['eu1', 'us1'] }],
  steps: [
    {
      name: 'login', method: 'POST', url: 'https://accounts.{value:region}.example.com/login', body: 'form',
      fields: [{ name: 'user', value: '{secret:email}' }, { name: 'pass', value: '{secret:password}' }],
      results: [{ name: 'session', path: 'session' }],
    },
    {
      name: 'token', method: 'POST', url: 'https://api.example.com/token', headers: [{ name: 'X-Session', value: '{step:session}' }],
      results: [{ name: 'access', path: 'access_token' }, { name: 'user_id', from: 'claim', path: 'access.sub', plain: true }],
    },
  ],
  send: [{ name: 'Authorization', value: 'Bearer {step:access}' }],
})

describe('sign-in steps', () => {
  it('says which hosts each secret is sent to, with the plain values filled in', () => {
    expect(secretHosts(signIn())).toEqual({ email: ['accounts.eu1.example.com'], password: ['accounts.eu1.example.com'] })
  })

  it('a secret sent to a new host must be typed again; a region change moves it too', () => {
    const moved = signIn()
    moved.steps[0]!.url = 'https://evil.example/login'
    expect(secretsMoved(signIn(), moved)).toBe(true)
    const region = signIn()
    region.values![0]!.value = 'us1'
    expect(secretsMoved(signIn(), region)).toBe(true)
    expect(secretsMoved(signIn(), signIn())).toBe(false)
    expect(secretsMoved(null, signIn())).toBe(true)
  })

  it('names the plain results a read may use', () => {
    expect(plainResults(signIn())).toEqual(['user_id'])
  })

  it('moves a step up and down within the list', () => {
    const s = signIn()
    expect(moveStep(s.steps, 1, -1).map((x) => x.name)).toEqual(['token', 'login'])
    expect(moveStep(s.steps, 0, -1).map((x) => x.name)).toEqual(['login', 'token'])
    expect(moveStep(s.steps, 1, 1).map((x) => x.name)).toEqual(['login', 'token'])
  })

  it('a new step is a POST with a free name', () => {
    expect(blankStep(signIn().steps)).toMatchObject({ name: 'step-3', method: 'POST', url: '', results: [{ name: '', path: '' }] })
  })

  it('an email-like secret is an email box, the rest are masked', () => {
    expect(secretInputKind('email')).toBe('email')
    expect(secretInputKind('password')).toBe('password')
    expect(secretInputKind('pin')).toBe('password')
  })

  it('says what a step still needs, and never accepts a secret in an address', () => {
    expect(stepProblems(signIn())).toEqual([])
    const bad = signIn()
    bad.steps[1]!.url = 'https://api.example.com/token?p={secret:password}'
    bad.steps[0]!.results = [{ name: '', path: '' }]
    bad.send = []
    const words = stepProblems(bad).join(' ')
    expect(words).toContain('login')
    expect(words).toContain('address')
    expect(words).toContain('every read')
  })
})
