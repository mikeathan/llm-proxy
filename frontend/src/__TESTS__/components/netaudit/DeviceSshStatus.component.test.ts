import { mount, RouterLinkStub } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import DeviceSshStatus from '../../../components/netaudit/DeviceSshStatus.vue'
import { toFinding, toNetwork } from '../../../router/routes'
import type { NetworkDevice, ScanFinding } from '../../../types/netaudit'

const device = (over: Partial<NetworkDevice>): NetworkDevice => ({ mac: 'aa', ip: '192.168.1.5', first_seen: '', last_seen: '', approved: true, randomized: false, new: false, ...over }) as NetworkDevice
const show = (over: Partial<NetworkDevice>, problems: ScanFinding[] = []) => mount(DeviceSshStatus, { props: { device: device(over), problems }, global: { stubs: { RouterLink: RouterLinkStub } } })
const links = (w: ReturnType<typeof show>) => w.findAllComponents(RouterLinkStub).map((l) => l.props('to'))
const at = '2026-12-26T02:00:00Z'

describe('DeviceSshStatus', () => {
  it('links a server that takes passwords to its problem', () => {
    const problem = { key: 'k1', check: 'ssh_password_login', port: 22 } as ScanFinding
    expect(links(show({ ssh_logins: [{ device: '192.168.1.5', port: 22, state: 'passwords', checked_at: at }] }, [problem]))).toEqual([toFinding('k1')])
  })

  it('links one not checked to the nightly check switch', () => {
    expect(links(show({ open_ports: [22] }))).toEqual([toNetwork('modules', '#module-ssh_login_checks')])
  })

  it('offers no link for keys only, and says when a device is left out', () => {
    expect(links(show({ ssh_logins: [{ device: '192.168.1.5', port: 22, state: 'keys_only', checked_at: at }] }))).toEqual([])
    const skipped = show({ open_ports: [22], skip_ssh_check: true })
    expect(links(skipped)).toEqual([])
    expect(skipped.text()).toContain('Left out of the nightly SSH check')
  })

  it('shows nothing for a device without SSH', () => {
    expect(show({ open_ports: [80] }).find('[data-test="device-ssh"]').exists()).toBe(false)
  })
})
