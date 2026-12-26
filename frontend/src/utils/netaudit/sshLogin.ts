import { SSH_INTERACTIVE, SSH_KEYS_ONLY, SSH_NOT_CHECKED, SSH_PASSWORD_CHECK, SSH_PASSWORDS, SSH_PASSWORDS_EARLIER, SSH_SERVICE_PORT, SSH_UNANSWERED } from '../../constants/netaudit'
import { formatAbsoluteTime } from '../format/time'
import type { NetworkDevice, ScanFinding, SSHLine, SSHLogin, SSHLoginState } from '../../types/netaudit'

const WORDS: Record<SSHLoginState, (on: string) => string> = { keys_only: SSH_KEYS_ONLY, passwords: SSH_PASSWORDS, keyboard_interactive: SSH_INTERACTIVE }

function lineOf(l: SSHLogin): SSHLine {
  if (l.state) return { port: l.port, state: l.state, text: WORDS[l.state](formatAbsoluteTime(l.checked_at ?? '')) }
  if (l.attempted_at) return { port: l.port, state: 'unanswered', text: SSH_UNANSWERED(formatAbsoluteTime(l.attempted_at)) }
  return { port: l.port, state: 'unknown', text: SSH_NOT_CHECKED }
}

/**
 * How each SSH server of a device lets people sign in. A port with an open password-login problem and no answer of its own says it
 * takes passwords. A device with the SSH port open and nothing known says it was not checked, never that it is fine; a device with
 * neither has no line.
 */
export function sshLines(device: Pick<NetworkDevice, 'ssh_logins' | 'open_ports'>, problems: readonly ScanFinding[] = []): SSHLine[] {
  const lines = new Map<number, SSHLine>()
  if (device.open_ports?.includes(SSH_SERVICE_PORT)) lines.set(SSH_SERVICE_PORT, { port: SSH_SERVICE_PORT, state: 'unknown', text: SSH_NOT_CHECKED })
  for (const l of device.ssh_logins ?? []) lines.set(l.port, lineOf(l))
  for (const f of problems) {
    if (f.check !== SSH_PASSWORD_CHECK || !f.port) continue
    const state = lines.get(f.port)?.state
    if (!state || state === 'unknown' || state === 'unanswered') lines.set(f.port, { port: f.port, state: 'passwords', text: SSH_PASSWORDS_EARLIER })
  }
  return [...lines.values()].sort((a, b) => a.port - b.port)
}
