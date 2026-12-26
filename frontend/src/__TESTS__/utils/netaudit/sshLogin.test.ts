import { describe, expect, it } from 'vitest'
import { sshLines } from '../../../utils/netaudit/sshLogin'
import type { ScanFinding } from '../../../types/netaudit'
import { webAddress } from '../../../utils/netaudit/webAddress'

const at = '2026-12-26T02:00:00Z'

describe('sshLines', () => {
  it('words each state and never calls an unchecked server fine', () => {
    const lines = sshLines({ ssh_logins: [
      { device: 'd', port: 22, state: 'keys_only', checked_at: at },
      { device: 'd', port: 2222, state: 'passwords', checked_at: at },
      { device: 'd', port: 2223, state: 'keyboard_interactive', checked_at: at },
      { device: 'd', port: 2224, attempted_at: at },
    ] })
    expect(lines.map((l) => l.state)).toEqual(['keys_only', 'passwords', 'keyboard_interactive', 'unanswered'])
    expect(lines[0]!.text).toContain('keys only')
    expect(lines[2]!.text).not.toContain('keys only')
    expect(lines[3]!.text).toContain('did not answer')
  })

  it('says not checked for an open SSH port with no record, and nothing without one', () => {
    expect(sshLines({ open_ports: [22] }).map((l) => l.text)).toEqual(['not checked'])
    expect(sshLines({ open_ports: [80] })).toEqual([])
  })
})

describe('sshLines with problems on the device', () => {
  const problem = { check: 'ssh_password_login', port: 22 } as ScanFinding

  it('never says not checked beside an open problem that says it takes passwords', () => {
    for (const device of [{ open_ports: [22] }, { ssh_logins: [{ device: 'd', port: 22, attempted_at: at }] }, {}]) {
      expect(sshLines(device, [problem]).map((l) => l.state)).toEqual(['passwords'])
    }
  })

  it('keeps an answer over an older problem, and lists port 22 beside another port', () => {
    const lines = sshLines({ open_ports: [22, 2222], ssh_logins: [{ device: 'd', port: 2222, state: 'keys_only', checked_at: at }] })
    expect(lines.map((l) => [l.port, l.state])).toEqual([[22, 'unknown'], [2222, 'keys_only']])
  })
})

describe('webAddress', () => {
  it('opens only plain web addresses', () => {
    expect(webAddress('http://192.168.1.5:8080/')).toBe('http://192.168.1.5:8080/')
    for (const bad of ['javascript:alert(1)', 'data:text/html,x', 'http://a:b@host/', 'RT-AX88U', '', undefined]) expect(webAddress(bad)).toBe('')
  })
})
