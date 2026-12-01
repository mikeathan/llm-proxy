import type { ChoiceOption } from '../types/ui'
import type { NetworkSettingsGroup } from '../types/routes'
import type { AirBand, AirRing, DeviceAction, DeviceFilter, DeviceStatus, HelpSection, IPv6DiscoveryProblem, NearbyFilter, NearbyKind, NearbyStatus, NetauditHelpTopic, NetauditViewMode, ProblemLayout, RequirementCode, DestinationTable, TrafficKindWord, TrafficWhereView, RequirementCopy } from '../types/netaudit'

// Network scan screens (plan network-audit, F-A): wording and fixed choices. The server names what is missing; the
// words around it live here.

export const NETAUDIT_VIEW_KEY = 'netaudit-view'
export const NETAUDIT_VIEW_VERSION = 1
export const DEFAULT_VIEW_MODE: NetauditViewMode = 'simple'

export const PROBLEM_LAYOUT_KEY = 'netaudit-problem-layout'
export const PROBLEM_LAYOUT_VERSION = 1
export const DEFAULT_PROBLEM_LAYOUT: ProblemLayout = 'check'

/** The Help button shows only a "?" to save width, so this is its name for a screen reader and its tooltip. */
export const HELP_LABEL = 'Help'

export const VIEW_MODE_OPTIONS: ChoiceOption[] = [
  { value: 'simple', label: 'Simple' },
  { value: 'advanced', label: 'Advanced' },
]

/** How long accepting a finding lasts; the server also refuses anything else it does not allow. */
export const DEFAULT_ACCEPT_DAYS = 90
export const ACCEPT_DAY_OPTIONS: ChoiceOption[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
]
export const ACCEPT_NOTE_MAX = 200
/** The most ports one deep check looks at (the server's netaudit.MaxDeepPorts). */
export const MAX_DEEP_PORTS = 16
/** The most ports one device's expectation may list; the server refuses more. */
export const MAX_EXPECTED_PORTS = 64

export const HELP_TOPIC_LABELS: Record<NetauditHelpTopic, string> = {
  basics: 'The basics',
  setup: 'Setting it up',
  reports: 'Reading a report',
  vulns: 'Known vulnerabilities',
  devices: 'New devices',
  nearby: 'Nearby devices',
  fixes: 'Fixing a finding',
  deep: 'The deep check',
  safety: 'Is it safe?',
  words: 'Words explained',
}

export const HELP_SECTIONS: Record<NetauditHelpTopic, HelpSection> = {
  basics: {
    title: HELP_TOPIC_LABELS.basics,
    paragraphs: [
      'A network scan looks at the devices on your own network and lists which doors are open on each one: the services that answer when something knocks.',
      'It only looks. It never changes a device, signs in to one or tries passwords.',
      'A nightly audit runs a scan on a schedule and tells you only what is new since the last time.',
      'Checks look for common weak settings on the services found: SMBv1, anonymous FTP, Telnet, a VNC, Redis, MongoDB, Memcached or MQTT broker with no password, an open Docker control port, Android debug bridge, open proxy, Elasticsearch, X11, rsync, Kubernetes or etcd port, expired or weak certificates, weak SSH settings and a few more. They only read; nothing tries a password and nothing changes on a device.',
    ],
  },
  setup: {
    title: HELP_TOPIC_LABELS.setup,
    paragraphs: [
      'Scanning stays off until you choose which network may be scanned. Use "Use my network" for your home or office network, or add addresses by hand in Advanced.',
      'A better scan needs a free program called nmap on the computer that runs this app. Without it only a limited scan (open ports, no names) works, and nightly audits do not run.',
      'The scan is also off while network access for agents is switched off in Sandboxing.',
    ],
  },
  reports: {
    title: HELP_TOPIC_LABELS.reports,
    paragraphs: [
      'Problems the checks found come first, grouped by kind: the same problem on several devices is one card that lists each place, with the fix written once. Below them, each device lists the services that answered. "New" means the last scan did not show it before. Something marked "Gone" was seen earlier and has disappeared.',
      'The first scan has nothing to compare with, so it marks nothing as new: what it found is saved as the baseline, and later scans point out what changed. Ports the scan could not identify are folded into one line per device.',
      '"This is fine" hides a finding you expect, such as your own file server, for 30 days, 90 days or a year. It comes back if the service changes, and you can take it back at any time.',
      'In Advanced, "Set as expected" on a device saves the ports open on it now as what it should offer. After that, any other open port is reported as a problem, and so is a listed port that stops answering. "Edit expected" changes the list, and "Remove expected" takes it back. Devices are told apart by their address, so if your router gives a device a new address, set it again.',
      'A scan can run out of time on a slow device, and is tried a second time before it gives up. Such a device is reported as not scanned to completion; that is not the same as having no open doors. In Advanced settings, "Time allowed per device" gives slow devices longer.',
    ],
  },
  vulns: {
    title: HELP_TOPIC_LABELS.vulns,
    paragraphs: [
      'When a scan recognises a program and its version, such as OpenSSH 9.6, the audit can compare it with a list of publicly known security flaws kept on this computer. If the version is on the list, the report says the software may be affected by those flaws.',
      '"May be affected" is not proof. A version number can look old while the maker has already fixed the flaw (Linux distributions often do), and some flaws only matter in a particular setup. If you have checked, use "This is fine" and it stays quiet until a new flaw appears for that version.',
      'The list comes from the U.S. National Vulnerability Database (NVD) and, to rank what matters first, CISA\'s Known Exploited Vulnerabilities catalog, which names flaws attackers are already using. Download it from Network → Settings. More than 100 MB is fetched, only when you press the button; the scan itself never uses the Internet.',
      'It can only look at what the scan recognised. Many routers, cameras and phones do not say which program or firmware they run, so they are not covered, and the report says how many services were looked at. Silence from this check does not mean a device is safe.',
      'Without the list, audits still run and say that the check was skipped. You can turn the check off for one audit in its settings.',
      'If this computer cannot reach the Internet, fetch the two files on another computer and pick them under "Import a file instead" (Advanced, or after a download stops). Importing asks for your passphrase again, because it replaces what every audit compares with.',
    ],
  },
  nearby: {
    title: HELP_TOPIC_LABELS.nearby,
    paragraphs: [
      'Nearby asks the whole network what each device is. It sends two small questions at once: one over mDNS ("which services do you offer?", how printers, TVs and cameras announce themselves) and one over UPnP ("who are you?"). It listens for about five seconds and keeps only the device type, the services, port numbers and a cleaned name, maker and model.',
      'It is off until you turn it on in Settings, and turning it on asks for your passphrase. Nothing is sent to the internet.',
      'What a device says is only a claim, so a type is shown as "advertises as". A device can say anything, which is why the problems Nearby reports use fixed words and never repeat what a device said.',
      'Silence is not proof. Some routers and access points block these questions, and some devices stay quiet, so a device that did not answer is shown as "not heard", never as gone, and a problem does not clear just because a look was quiet.',
      'A problem Nearby can report: a device that says it is an internet gateway but is not your router. The Fix button opens the steps.',
    ],
  },
  devices: {
    title: HELP_TOPIC_LABELS.devices,
    paragraphs: [
      'This computer keeps a list of the devices it has seen on your network, told apart by their hardware (MAC) address, which is read from this computer\'s own list of neighbours. It cannot see devices on another network, or what any device sends.',
      'The first time it looks, every device it finds counts as yours. After that a device it has not seen before is reported as new, until you press "It\'s mine" or give it a name. Naming a device also means you want to hear if it goes missing for three days.',
      'Phones and laptops often use a private hardware address to avoid being tracked. They are reported as new, but only as a note, and never as missing. Some phones pick a different private address every time they join, so each rejoin looks like a new device and sends a message. To stop that for your own phone, open its settings for this Wi-Fi network and use the phone\'s real address (iPhone: turn off Private Wi-Fi Address; Android: choose "Use device MAC"), join again, and press "It\'s mine" once.',
      '"Look for new devices" checks every few minutes, not only at night, and sends one short message when something new shows up. The message lists the addresses of the new devices, never their names. It is off until you turn it on. It needs Linux and at least one chat connector; otherwise it says so here.',
      'If the router\'s own hardware address changes, the report says so in red. A replaced or reset router does this, but so does someone pretending to be the router to read your traffic, so check before you confirm. Confirming asks for your passphrase again.',
      'An address that now belongs to a different device than the one you approved, one device answering for several addresses, and a device that answers the network but nothing else are reported as well. Each has a note on what is harmless and what is not.',
      'A full audit also asks your router, once, whether it offers UPnP: a setting that lets any device on the network open a port to the internet by itself. It is common and often needed by games and video calls, but malware uses it too, so it is reported as a note you can turn off in the router. It also reads the router\'s list of ports it has opened this way: each one is reported on the device it leads to, because anyone on the internet can try to connect to it.',
      'Decoy services are fake services on a few unused ports (an SSH login, file sharing and Telnet). Nothing on your network should ever use them, so a device that connects to one is probing for services, and you get a message with its address. They are off until you turn them on, and turning them on asks for your passphrase. If this computer has a firewall, allow the ports in. A scanner app on your own phone will also touch them; accept that finding.',
      'The IPv6 tab lists each device by its IPv6 addresses. Without help, this computer only knows devices it has already talked to, so "Look for IPv6 devices" makes each look send one small message to the devices on your network asking them to announce themselves. It needs a one-time setting on this computer (the screen shows the command if it is missing). The first look after you turn it on counts what it finds as yours; later arrivals are reported as new. A device found only over IPv6 is listed and you are told about it, but it has no finding of its own.',
      'A full audit also remembers each SSH server\'s host keys and each web service\'s certificate, and reports one that was replaced: a reinstalled server does this, and so does someone pretending to be it. A certificate renewed under the same name and issuer is only a note.',
    ],
  },
  fixes: {
    title: HELP_TOPIC_LABELS.fixes,
    paragraphs: [
      'For a problem a check found, "How to fix it" opens the steps, what could go wrong and how to undo it. The app never changes a device for you: you apply the fix yourself.',
      'After you have done it, press "I\'ve done this". That only records what you did and when. The problem stays in the report until a scan no longer finds it.',
      'If the next scan still shows it, the report says so plainly ("Still showing after you marked it fixed"). Check the steps again, or use "This is fine" if you have decided to live with it. If the scan no longer finds it, the report lists it as fixed and says you marked it.',
      'Marking something as done never hides it and never changes the alerts you get. "Take back" removes your mark.',
      'In Advanced, the commands are there to copy. Read each one first: they are written for common systems and yours may differ.',
    ],
  },
  deep: {
    title: HELP_TOPIC_LABELS.deep,
    paragraphs: [
      'The deep check looks harder at one device, and only when you ask for it from the Advanced view. It is the one thing here that sends more than ordinary connections, so it never runs on a schedule and no assistant can start it. You confirm your passphrase first.',
      'It reads which ports the last scan found open and looks at those, up to 16. On a service that speaks TLS (secure web pages and similar) it opens about 60 connections in a row to list which TLS versions and ciphers the service still accepts. A fragile device, such as an old printer or camera, can slow down or restart under that.',
      'On an SSH service it starts one login with a made-up user name, only to learn whether the server accepts passwords. It guesses no password and changes nothing, but the device will log a failed login from this computer.',
      'It reports old TLS versions, weak ciphers and SSH password login. A device with no TLS or SSH service gives it nothing to look at: the result then says so, which is not the same as nothing being wrong.',
      'A device can be checked once every ten minutes. The result is kept, and every later nightly audit carries its findings, marked with the date of the deep check, until the device is checked again (after 90 days an old result is dropped).',
    ],
  },
  safety: {
    title: HELP_TOPIC_LABELS.safety,
    paragraphs: [
      'Only addresses inside your home or office network can be scanned. Internet addresses are always refused, whatever you type.',
      'A normal scan or audit only looks: it never signs in to a device or tries a password. The deep check is the one exception, and it is described in its own part of this help.',
      'The scan runs in a private folder, and the program is limited to it by the operating system where that is possible. Where it is not, scans refuse to run unless you allow it for development.',
      'Nightly audits use a model that runs on this computer, so the list of your devices never leaves it.',
      'The Internet view is one of two exceptions to that. It is off until you turn it on. When it is on, each nightly audit asks your router for its internet address (or uses the one you typed in) and sends that address, and nothing else, to an outside scan database, which learns your public internet address and lists the ports it has seen open there. Its information can be up to a week old. If the router does not share its address and you have not entered it, or the service cannot be reached, the audit says it could not look, which does not mean nothing is open.',
      'The Router DNS check is the other. It is off until you turn it on, and turning it on asks for your passphrase. When it is on, this computer asks your router for the address of a few well-known names, asks an outside resolver the same, and records whether the answers agree. The outside resolver learns the names it asks and your public internet address. It only keeps a record and raises no alert. If either side does not answer, that is recorded as not compared, which does not mean the answers agree.',
    ],
  },
  words: {
    title: HELP_TOPIC_LABELS.words,
    paragraphs: [
      'Port: a numbered door on a device. Each service listens at one, such as 22 for remote login or 443 for secure web pages.',
      'Range: a block of addresses, written like 192.168.1.0/24, which means every device from .1 to .254 on that network.',
      'Service: the program answering at a port. When the scan could only guess it from the port number, it says "(guess)".',
      'Confinement: the operating system keeping a program inside its own folder.',
    ],
  },
}

export const SIMPLE_USE_NETWORK = 'Use my network'
export const SIMPLE_ACCEPT = 'This is fine'

/** The readiness "confirm" fix the settings page can meet (the server's core/netaudit.ActionAllowUnconfined). */
export const ACTION_ALLOW_UNCONFINED = 'allow_unconfined'

export const REQUIREMENT_COPY: Record<RequirementCode, RequirementCopy> = {
  scope_empty: { title: 'Choose which network to look at', simple: 'Scanning is off until you say which network is yours.', help: 'setup' },
  host_network_off: { title: 'Network access is switched off', simple: 'This computer is not letting agents use the network, so nothing can be scanned.', help: 'setup' },
  nmap_missing: { title: 'A helper program is missing', simple: 'A free program called nmap gives better results. Until it is installed only a limited scan works.', help: 'setup' },
  vuln_data_missing: { title: 'Known-vulnerability data is not downloaded', simple: 'Audits still run, but they skip the check for known software flaws until the data is downloaded.', help: 'vulns' },
  vuln_data_old: { title: 'Known-vulnerability data is out of date', simple: 'Audits compare against an old list, so newer software flaws are missed. Updating downloads more than 100 MB.', help: 'vulns' },
  testssl_missing: { title: 'A closer look at encryption is not installed', simple: 'The deep check still works, using nmap alone. A free program called testssl.sh gives it a closer look at encryption. It is optional.', help: 'deep' },
  no_sandbox: { title: "This computer can't fence the scan in", simple: 'Scans will not run here unless you allow them without that protection.', help: 'safety' },
}

/** The readiness notices (not requirements) about the vulnerability data; they never stop a scan. */
export const VULN_NOTICES: readonly string[] = ['vuln_data_missing', 'vuln_data_old']
/** The one notice the banner can act on in place: the data is held but old. */
export const VULN_OLD_NOTICE = 'vuln_data_old'

/** The agent profile whose automations scan the network; their pages show the readiness banner and the report. */
export const AUDITOR_PROFILE = 'security-auditor'

/** The playbook an audit starts from; it declares the agent, network access, journal and first schedule it needs. */
export const AUDIT_PLAYBOOK = 'network-audit'

/** The page anchor of the scan-time control, so a warning can take you straight to it. */
export const SCAN_TIME_ANCHOR = 'scan-time'

/** The per-device time limits the server offers (netaudit.AllowedDeviceTimeouts); 0 is each depth's standard. */
export const DEVICE_TIME_OPTIONS: ChoiceOption[] = [
  { value: '0', label: 'Standard' },
  { value: '5', label: '5 minutes' },
  { value: '10', label: '10 minutes' },
]

/** The depths an audit may scan at. */
export const SCAN_DEPTH_OPTIONS: ChoiceOption[] = [
  { value: 'thorough', label: 'Thorough (a few minutes)' },
  { value: 'quick', label: 'Quick (seconds)' },
]

/** How far back an audit's assessment reads. */
export const SCAN_WINDOW_OPTIONS: ChoiceOption[] = [
  { value: 'day', label: 'The last day' },
  { value: 'week', label: 'The last week' },
]

/** The wording around the vulnerability data: where it comes from, and what a match does and does not say. */
export const VULN_ATTRIBUTION = "Data from the U.S. National Vulnerability Database (NVD) and CISA's Known Exploited Vulnerabilities catalog. Not endorsed by NIST or CISA."
export const VULN_NOT_PROOF = 'A match means the software may be affected, not proof that it is: the maker may have fixed it without changing the version number.'
export const VULN_IMPORT_INTRO = 'If this computer cannot download the data, fetch the file on another computer and pick it here. It is checked before it is used, and nothing in it is shown. Pick the compressed .gz file as NVD publishes it: it is much smaller than the unpacked one.'
/** The two official files an import takes, with where to get each (the same fixed addresses the download uses). */
export const VULN_IMPORT_FILES: readonly { source: 'nvd' | 'kev'; name: string; where: string }[] = [
  { source: 'nvd', name: 'NVD yearly file', where: 'https://nvd.nist.gov/feeds/json/cve/2.0/nvdcve-2.0-YEAR.json.gz' },
  { source: 'kev', name: "CISA's exploited list", where: 'https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json' },
]
export const VULN_DOWNLOAD_SIZE = 'Downloading fetches more than 100 MB, only when you press the button.'

/** Network · Devices: the words the card uses. */
export const DEVICES_TITLE = 'Devices on your network'
export const DEVICES_LOAD_FAILED = 'The list of devices could not be read.'
export const DEVICES_ACTION_FAILED: Record<DeviceAction, string> = {
  name: 'The name could not be saved.',
  approve: 'The device could not be approved.',
  important: 'The mark could not be saved.',
  forget: 'The device could not be removed from the list.',
  'dismiss-suggestion': 'The suggested name could not be dismissed.',
  'confirm-gateway': 'The router\'s address could not be confirmed.',
}
export const SUGGESTION_DISMISS = 'Not this'
export const UNNAMED_HINT = 'A name lets the check tell you when a device you know has not been on the network for days. A phone with a private address, or a device with no IPv4 address, is not counted, because that check cannot follow it.'
export const PRESENCE_LOAD_FAILED = 'The new-device check could not be read.'
export const PRESENCE_SAVE_FAILED = 'The new-device check could not be changed.'
export const PRESENCE_HINT = 'Notices a device that was not on the network before and messages you.'
export const PRESENCE_DETAILS = 'Looks for a device that was not on the network before, and sends you a short message the first time one shows up. It only connects to the networks allowed above; it never looks at what a device sends.'
export const IPV6_LOAD_FAILED = 'The IPv6 setting could not be read.'
export const IPV6_HINT = 'Finds devices that only show up over IPv6.'
export const IPV6_DETAILS = 'Some devices only show up over IPv6. Each look sends one small message to the devices on your network asking them to announce themselves, and lists the ones that answer. It does not scan or connect to anything.'
export const IPV6_FIX_COMMAND = 'sudo sysctl -w net.ipv4.ping_group_range="0 2147483647"'
export const IPV6_FIX_KEEP_COMMAND = 'echo \'net.ipv4.ping_group_range = 0 2147483647\' | sudo tee /etc/sysctl.d/90-ping-group.conf'
export const IPV6_PROBLEMS: Record<IPv6DiscoveryProblem, string> = {
  not_permitted: 'This computer does not let the program send that message (the ping_group_range setting). Run this on the computer, then look again. It also lets other accounts on it send pings.',
  unavailable: 'Only a Linux computer can look for IPv6 devices.',
  failed: 'The message could not be sent. Check the server log, then look again.',
}
export const IPV6_FIX_KEEP_NOTE = 'To keep it after a restart:'
export const DEVICES_NONE_YET = 'none yet'
/** A device counts as online when it was seen this recently. The server keeps when a device was last seen, not whether it is there now; 30 minutes is the longest gap the new-device check can be set to. */
export const DEVICE_ONLINE_WINDOW_MS = 30 * 60 * 1000
export const DEVICE_FILTER_LABEL = 'Show devices'
export const DEVICE_FILTERS: readonly DeviceFilter[] = ['all', 'attention', 'online', 'offline', 'unnamed']
export const DEVICE_FILTER_LABELS: Record<DeviceFilter, string> = { all: 'All', attention: 'Needs a look', online: 'Online', offline: 'Offline', unnamed: 'Unnamed' }
export const DEVICE_GROUP_TITLES: Record<DeviceStatus, string> = { attention: 'Needs a look', online: 'Online', offline: 'Offline' }
export const DEVICE_SEARCH_LABEL = 'Search devices'
export const DEVICE_SEARCH_PLACEHOLDER = 'Search by name or address'
export const DEVICES_NO_MATCH = 'No device matches. Clear the search or choose All.'
export const DEVICES_CHECK_OFF = 'The new-device check is off, so Online is only as fresh as the last scan. Turn it on in Network → Settings.'
export const deviceCount = (count: number) => `${count} ${count === 1 ? 'device' : 'devices'}`
export const DEVICE_NAME_MAX = 40
export const DEVICE_UNNAMED = 'Unknown device'
export const DEVICE_PRIVATE = 'Phone or laptop (private address)'
export const DEVICES_EMPTY = 'No devices seen yet. Turn on the new-device check in Network → Settings, or run a network audit.'
export const UDP_COVERAGE = (scanned: number, total: number, oldest: string): string =>
  `UDP scan kept for ${scanned} of ${total} ${total === 1 ? 'device' : 'devices'}, the oldest ${oldest}. A device never scanned has not been checked for UDP services.`
export const DEVICES_BASELINE_NOTE = 'The first look is taken as the normal state: every device found then counts as approved, and only later arrivals are reported.'
export const GATEWAY_CHANGED_TITLE = 'The router\'s hardware address changed'
export const GATEWAY_CHANGED_BODY = 'Something else may be answering for the router, which would let it read or change the network\'s traffic. A replaced or reset router does this too. If you know why, confirm it.'
export const FORGET_CONFIRM = {
  title: 'Remove this device from the list?',
  message: 'It will come back as a new device if it is still on the network.',
  confirmText: 'Remove',
} as const

/** Network · Settings · Decoy services: the words the card uses. */
export const DECOYS_TITLE = 'Decoy services'
export const SCAN_PROFILES_TITLE = 'Scan types the assistant may use'
export const SCAN_PROFILES_HINT = 'The scans a chat or an automation can ask for, lightest first. Turning one off stops it everywhere at once. Turning one on asks for your passphrase, because it lets scans send more.'
export const SCAN_PROFILES_LOAD_FAILED = 'The scan types could not be read.'
export const SCAN_PROFILES_SAVE_FAILED = 'The scan type could not be changed.'
export const DECOYS_LOAD_FAILED = 'The decoy services could not be read.'
export const DECOYS_CLEAR_FAILED = 'The list could not be cleared.'
export const DECOYS_CLEAR_LABEL = 'Clear list'
export const DECOYS_CLEAR_TITLE = 'Clear the list of connections?'
export const DECOYS_CLEAR_MESSAGE = 'The list of devices that connected to a decoy is emptied. The decoy services stay as they are, and the next connection is listed and alerted again.'
export const DECOYS_HINT = 'Fake services that note any device that connects to them.'
export const DECOYS_DETAILS = 'Fake services on a few unused ports that nothing on your network should ever use. A device that connects to one is probing for services, which is what an intruder or malware does first. They only note who connected; they read a few bytes, throw them away and run nothing. Off until you turn them on, and turning them on asks for your passphrase. A scanner app on your own phone or laptop will also touch them; accept that finding.'
export const DECOYS_FIREWALL = 'If this computer has a firewall, the ports must be allowed in, or connections never arrive.'
export const DECOYS_CONNECTIONS_TITLE = 'Connections'
export const DECOYS_NEEDS_LOOK = 'Needs a look'
export const DECOYS_NONE = 'Nothing has connected to a decoy.'

/** The Network page: tabs, headlines and the words around the numbers. */
export const NETWORK_TAB_LABELS = { modules: 'Modules', settings: 'Settings' } as const
export const NETWORK_TITLE = 'Network'
export const NETWORK_SUBTITLE = 'Who is on your network, what needs a look, and what changed.'
export const NETWORK_OVERVIEW_LOAD_FAILED = 'The network overview could not be read.'
export const NETWORK_REFRESH_MS = 60_000
export const NETWORK_TREND_DAYS = 30
export const NETWORK_POSTURE_HEADLINES = {
  unknown: 'Not looked at yet',
  quiet: 'Your network looks as you left it',
  attention: 'Something needs a look',
} as const
export const NETWORK_POSTURE_UNKNOWN_NEXT = 'Turn on the new-device check in Devices, or set up a network audit, and this page fills in.'
export const NETWORK_NO_AUDIT = 'No network audit is set up, so findings are not shown.'
export const DEVICE_SETTINGS_TITLE = 'Devices'
export const AUDIT_HISTORY_SHOWN = 5
export const AUDIT_HISTORY_LABEL = 'Recent runs'
export const SETTINGS_SAVES_AT_ONCE = 'Every change saves at once.'
export const SETTINGS_WATCHING_TITLE = 'Watching for changes'
export const SETTINGS_EXTRAS_TITLE = 'Optional extras'
/** Which Settings group holds the details of a module that has any; a module not listed is in the first group. */
export const MODULE_SETTINGS_GROUP: Readonly<Record<string, NetworkSettingsGroup>> = {
  presence: 'devices', wifi_lookalikes: 'devices', nearby: 'devices', decoys: 'devices', router_log: 'router', dns_check: 'router',
  outside_lookup: 'outside', known_bad: 'outside', phone_home: 'outside',
}
export const SETTINGS_GROUPS_LABEL = 'Network settings'
/** The groups of the Settings tab: what each is called and the one line that says what is inside, so a setting is found by its job. */
export const SETTINGS_GROUP_COPY: Readonly<Record<NetworkSettingsGroup, { label: string; hint: string }>> = {
  scanning: { label: 'What to scan', hint: 'Which networks may be scanned, and how long a scan may spend on one device.' },
  devices: { label: 'Devices & Wi-Fi', hint: 'What is kept an eye on among the devices: new devices, decoy services, nearby devices and Wi-Fi look-alikes.' },
  router: { label: 'Router', hint: 'What the router tells this computer: its log, the connections it is read for, and a check of its DNS.' },
  outside: { label: 'Outside services', hint: 'Looks that ask a service on the internet. Each stays off until you turn it on here.' },
  data: { label: 'Downloaded data', hint: 'Tables kept on this computer so a check can run without asking anyone: known flaws, Ubuntu security notices, and who runs each internet address and where it is used (for Traffic).' },
  helper: { label: 'Privileged helper', hint: 'The small program that lets this one computer do the few things that need more rights, and the actions it may take.' },
}
export const ADVANCED_SETTINGS_TITLE = 'Advanced'
export const MORE_ACTIONS_LABEL = 'More actions'
export const AUDITS_NONE = 'Scan on a schedule and be told only what is new, changed or gone. This opens the new automation form with everything filled in; you can change any of it.'
export const AUDITS_SET_UP = 'Set up a network audit'
export const AUDITS_ADD_ANOTHER = 'Add another audit'
export const AUDITS_ADD_ANOTHER_HINT = 'Another audit can use a different schedule, depth or ports. All audits use the networks allowed in Network → Settings.'
export const AUDITS_FIX_FIRST = 'Fix the items at the top of the page first.'
export const AUDITS_NEED_NETWORK = 'Scanning is off until a network is allowed.'
export const AUDITS_OPEN_SETTINGS = 'Choose the networks in Settings'
export const NETWORK_NEXT_DEVICES = 'Review devices'
export const NETWORK_NEXT_FINDINGS = 'Review findings'
export const NETWORK_NEXT_SET_UP_AUDIT = 'Set up a network audit'
export const NETWORK_NEXT_TURN_ON_CHECK = 'Turn on the new-device check'
export const NETWORK_CHECK_PROBLEM = 'The new-device check cannot look right now'
export const NETWORK_RECENT_TITLE = 'What changed lately'
export const NETWORK_RECENT_NONE = 'Nothing has changed in the last two weeks.'
export const NETWORK_AUDITS_TITLE = 'Network audits'
export const NETWORK_FINDINGS_NEEDS_AUDIT = 'Findings come from a network audit. Set one up and its results appear here.'
export const NETWORK_TREND_NOTE = 'Counts only, kept for 13 months. Looking never adds scanning: these come from checks that already run.'
export const NETWORK_POINTER_BODY = 'Part of Network: the devices, findings and what changed are on its board; this one runs and schedules the audit.'
export const NETWORK_POINTER_LINK = 'Open the Network board'

/** The name a device gave when asked: a hint, never the device's identity. */
export const SUGGESTION_NEW_DEVICE = (name: string): string => `It calls itself “${name}”. Anyone can choose that, so check it is yours first.`
export const SUGGESTION_APPROVED = (name: string): string => `It calls itself “${name}”.`
export const SUGGESTION_ACCEPT = 'Use this name'

/** Devices · Suggest names for devices. */
export const NAMES_LOAD_FAILED = 'The device names setting could not be read.'
export const NAMES_HINT = 'Asks devices you have not named what they call themselves.'
export const NAMES_DETAILS = 'Each look asks a device you have not named what it calls itself: one small question, no more than once a week for a device that answers, and less and less often for one that does not. The answer is only offered to you to confirm.'
export const FOLLOW_UP_HINT = 'Scans a device once, as soon as the new-device check finds it.'
export const FOLLOW_UP_DETAILS = 'When the new-device check finds a device nobody has approved or named, this runs one ordinary scan of that device alone, so you learn within minutes what it offers (an open Telnet port, a camera stream) instead of at the next nightly audit. The alert gives the count of open ports and what is worth a look; the nightly audit still compares it with the rest. It scans only inside your scan networks, one scan at a time, never the deep check, and no model is involved. Devices with a private hardware address (phones and laptops that change it) are left out, each device is scanned at most once a day, and no more than three an hour. Scans run one at a time, so a nightly audit that starts while one runs is told a scan is already running, as it is during a new-device sweep. It adds scan traffic during the day, so it is off until you turn it on, and turning it on asks for your passphrase. It needs the new-device check on.'
export const FOLLOW_UP_LOAD_FAILED = 'The scan-on-arrival setting could not be read.'

export const ROUTER_LOG_TITLE = 'Router log'
/** The extra router setting the Phone-home watch needs: the router must log the names devices ask for. */
export const ROUTER_LOG_DNS_NOTE = 'The Phone-home watch also needs the router to log DNS queries. On an Asuswrt-Merlin router, add the line log-queries to /jffs/configs/dnsmasq.conf.add, set the log level to debug (nvram set log_level=7, then nvram commit), and restart dnsmasq or the router. Other routers: look for "log DNS queries" in the router\'s settings.'
/** Advanced: how busy the router's DNS log is, so the limit on those lines can be tuned from the real rate. */
export const routerLogQueriesLine = (read: number, limited: number, peak: number, since: string): string =>
  `DNS lines since ${since}: ${read.toLocaleString('en-US')} read, ${limited.toLocaleString('en-US')} turned away by the limit, ${peak} in the busiest second.`
export const ROUTER_LOG_LOAD_FAILED = 'The router log setting could not be read.'
export const ROUTER_LOG_HINT = 'Lets the router tell this computer at once when a device joins.'
export const ROUTER_LOG_DETAILS = 'Lets your router tell this computer, as it happens, that a device was given an address or joined the Wi-Fi. If the list does not know the device, the presence check looks straight away instead of at its next turn, so a new device is noticed in seconds instead of minutes. It only wakes the check, and a device\'s own host name in the log may be offered as a name suggestion on the Devices card, which you confirm. The log also tells this computer when the router refuses a connection attempt from the internet: only the protocol and the port are counted, as a number for the day (shown on the Overview and the Timeline, never as an alert), and no address and no line of the log is kept. Nothing else from the log is kept, shown or acted on, and the list of devices still comes from this computer\'s own view of the network. Needs the presence check to be on. Off until you turn it on, and turning it on asks for your passphrase. Anything on your network can send a message that looks like the router; at worst that makes the check look early, never more than once a minute, or makes the day\'s count of refused attempts wrong.'
export const ROUTER_LOG_NOT_HEARD = 'Nothing has been heard from your router yet. Check the router setting and the redirect below.'
export const ROUTER_LOG_SETUP_TITLE = 'Point the router at this computer'
export const ROUTER_LOG_SETUP_STEPS = [
  "In the router's settings, open the system log and set the remote log server to this computer's address (the port stays 514).",
  'The router can only send to port 514, which the program may not open, so this computer passes it on to a port the program may use. Run the commands below once, on this computer. They are shown, not run for you.',
]
export const ROUTER_LOG_SETUP_COMMAND = [
  'sudo nft add table ip syslogredirect',
  "sudo nft 'add chain ip syslogredirect prerouting { type nat hook prerouting priority dstnat; policy accept; }'",
  'sudo nft add rule ip syslogredirect prerouting udp dport 514 redirect to :5514',
].join('\n')
export const ROUTER_LOG_SETUP_AFTER = 'These commands last until the next restart. To keep them, add the same table to /etc/nftables.conf and enable the nftables service. To check them, run "sudo nft list ruleset", or listen on port 5514 and see datagrams from the router arrive. To undo, run:'
export const ROUTER_LOG_UNDO_COMMAND = 'sudo nft delete table ip syslogredirect'

export const SCAN_CHECKS_HINT = 'Looks for common weak settings, read only.'
export const SCAN_CHECKS_DETAILS = 'SMBv1, anonymous FTP, a VNC or Redis with no password, exposed NFS shares, expired certificates and a few more. They only read; nothing tries a password and nothing changes on a device.'
export const SCAN_KNOWN_VULNS_HINT = 'Matches recognised software against publicly known flaws.'
export const SCAN_KNOWN_VULNS_DETAILS = 'Compares the software the scan recognises with a list of publicly known flaws kept on this computer. A match means it may be affected, not that it is. The list is downloaded in Network → Settings; without it the audit still runs and says this check was skipped.'

// Network → Devices → Internet view: the opt-in look at what the internet can reach.
export const OUTSIDE_LOOKUP_TITLE = 'Internet view'
export const OUTSIDE_LOOKUP_HINT = 'Asks an outside service which of your ports it can see open.'
export const OUTSIDE_LOOKUP_DETAILS = 'Each nightly audit asks your router for its internet address, then sends that address, and nothing else, to an outside scan database. That service learns your public internet address and that it is looked up from a home network. It answers with the ports it has seen open there; its information can be up to a week old, and it can miss a port. Any port it lists is reported as a finding on the router. It works only when your router tells this computer its internet address (UPnP) or you type that address in below, and it says so when it cannot look. It looks at your IPv4 address only: a device with its own public IPv6 address is reachable in other ways this check does not see. Off until you turn it on, and turning it on asks for your passphrase.'
export const OUTSIDE_LOOKUP_LOAD_FAILED = 'The internet view setting could not be read.'
export const OUTSIDE_LOOKUP_SAVE_FAILED = 'The internet view setting could not be changed.'
export const OUTSIDE_LOOKUP_NOT_YET = 'Not looked yet. The next nightly audit makes the first look.'
export const OUTSIDE_LOOKUP_UNKNOWN = 'That does not mean nothing is open.'
export const OUTSIDE_LOOKUP_NO_PORTS = 'no open ports'
export const OUTSIDE_LOOKUP_PORTS_SEEN = 'They are in Findings.'
export const OUTSIDE_LOOKUP_FAILED = 'The outside service could not be reached, so nothing was found. Check that internet access is allowed in the network settings.'
export const OUTSIDE_LOOKUP_LAST_LOOKED = 'Last looked'
export const OUTSIDE_LOOKUP_LISTS = 'the service lists'
export const OUTSIDE_LOOKUP_ON_ADDRESS = 'on your address.'
export const OUTSIDE_LOOKUP_READ_FAILED_TITLE = 'The internet view setting could not be read'
export const OUTSIDE_LOOKUP_READ_FAILED_NEXT = 'Check that the server is running, then retry.'
export const OUTSIDE_LOOKUP_READING = 'Reading the internet view setting'
export const OUTSIDE_LOOKUP_RETRY = 'Retry'
export const OUTSIDE_LOOKUP_INTERNET_OFF = 'internet_off'
export const OUTSIDE_LOOKUP_OPEN_SETTINGS = 'Open the guardrail settings'
export const OUTSIDE_LOOKUP_REASONS: Record<string, string> = {
  internet_off: 'Could not look: internet access is off, so nothing was sent. Allow "Internet" under "Agent network access" in Settings → Guardrails.',
  router_not_asked: 'Could not look: your router could not be asked this time. Nothing was sent.',
  upnp_off: 'Could not look: your router does not share its internet address (UPnP is off or does not answer). Nothing was sent.',
  no_address: 'Could not look: your router did not give an internet address. Nothing was sent.',
  private_address: 'Could not look: the internet address your router reports is a private one, which usually means another router sits in front of it. Nothing was sent.',
  shared_address: 'Could not look: your provider shares one internet address between many homes, so there is no address of yours to look up. Nothing was sent.',
  link_local_address: 'Could not look: your router has no internet address yet. Nothing was sent.',
}
export const OUTSIDE_LOOKUP_REASON_OTHER = 'Could not look. Nothing was sent.'
export const OUTSIDE_LOOKUP_AT_ENTERED = 'at the address you entered'
export const OUTSIDE_LOOKUP_DIFFERS = "Your router reports a different public address than the one you entered, so the one you entered may be out of date. The router's was used."
export const OUTSIDE_LOOKUP_ADDRESS_LABEL = 'Your public internet address (optional)'
export const OUTSIDE_LOOKUP_ADDRESS_HINT = 'Used only when your router does not share it (UPnP is off). Find it on your router\'s status page, often called "WAN IP" or "Internet IP". If your provider changes it, update it here. It is sent to the outside service like the one the router gives.'
export const OUTSIDE_LOOKUP_ADDRESS_SAVE = 'Save address'
export const OUTSIDE_LOOKUP_NEEDS_ADDRESS = ['upnp_off', 'no_address', 'private_address']
export const OUTSIDE_LOOKUP_URL_LABEL = 'Service address'
export const OUTSIDE_LOOKUP_URL_HINT = 'Must start with https://. Leave empty to use the default service.'
export const OUTSIDE_LOOKUP_URL_SAVE = 'Save address'
export const DNS_CHECK_TITLE = 'Router DNS check'
export const DNS_CHECK_HINT = 'Records whether your router and an outside resolver agree. It raises no alerts yet.'
export const DNS_CHECK_DETAILS = "Every so often this computer asks your router's DNS for a few names, then asks an outside resolver the same questions over HTTPS, and records whether the answers agree. A router that has been taken over can send you to the wrong place for a name; this is one way to notice. The outside resolver learns which names are asked and your public internet address. Names whose addresses never change are used, so a difference means something, and a connection that cannot be made is recorded as \"could not compare\", never as a match. It catches a router that redirects everything, not one that lies about a single site. For now it only keeps a record: after a week of results it will be decided whether a difference should raise an alert. Off until you turn it on, and turning it on asks for your passphrase."
export const DNS_CHECK_LOAD_FAILED = 'The DNS check setting could not be read.'
export const DNS_CHECK_SAVE_FAILED = 'The DNS check setting could not be changed.'
export const DNS_CHECK_READ_FAILED_TITLE = 'The DNS check setting could not be read'
export const DNS_CHECK_READ_FAILED_NEXT = 'Check that the server is running, then retry.'
export const DNS_CHECK_READING = 'Reading the DNS check setting'
export const DNS_CHECK_RETRY = 'Retry'
export const DNS_CHECK_INTERNET_OFF = 'internet_off'
export const DNS_CHECK_INTERNET_OFF_LINE = 'Internet access is off, so nothing could be compared and nothing was sent. Allow "Internet" under "Agent network access" in Settings → Guardrails.'
export const DNS_CHECK_LAN_OFF = 'lan_off'
export const DNS_CHECK_LAN_OFF_LINE = 'Local network access is off, so your router could not be asked and nothing was sent. Allow "Local network (LAN)" under "Agent network access" in Settings → Guardrails.'
export const DNS_CHECK_SERVER_LABEL = "Router's DNS address"
export const DNS_CHECK_SERVER_HINT = 'A private address such as 192.168.1.1. Leave empty to use your router (the default gateway). Change it only if your network hands out a different DNS server.'
export const DNS_CHECK_OPEN_SETTINGS = 'Open the guardrail settings'
export const DNS_CHECK_NOT_YET = 'Nothing compared yet. The first comparison is made soon after you turn it on.'
export const DNS_CHECK_NONE_COMPARABLE = 'Nothing could be compared yet: your router or the outside resolver did not answer. That does not mean the answers agree.'
export const DNS_CHECK_RECORD_ONLY = 'This only keeps a record.'
export const DNS_CHECK_NAMES_LABEL = 'Names to compare'
export const DNS_CHECK_NAMES_HINT = 'One per line, up to 5. Use names whose address never changes. Leave empty for the defaults.'
export const DNS_CHECK_INTERVAL_LABEL = 'How often to compare'
export const DNS_CHECK_URL_LABEL = 'Outside resolver address'
export const DNS_CHECK_URL_HINT = 'A DNS-over-HTTPS address that starts with https://. Leave empty to use the default.'
export const DNS_CHECK_LAST_CHECKED = 'Last checked'
export const DNS_CHECK_STOPPED_AFTER_RESTART = 'No check has run since the program started.'
export const DNS_CHECK_LAST_COMPARISON = 'The last comparison was'
export const DNS_CHECK_LATE_BUT = 'but one is due every'
export const DNS_CHECK_LATE_MAY_HAVE_STOPPED = 'minutes, so it may have stopped. If this stays, restart the program.'
export const DNS_CHECK_LAST_CHECK_WAS = 'The last check was'
export const DNS_CHECK_MAX_DIFFERENCES = 5
export const DNS_CHECK_NO_ADDRESS = 'no address'
export const DNS_CHECK_DIFFERENCES_TITLE = 'Differences'
export const DNS_CHECK_DIFFERENCES_HINT = 'A difference is not proof of a problem: some names answer differently by place and time. Only a difference that keeps coming back for a name that should not change is worth acting on.'
export const DNS_CHECK_ROUTER_SAID = 'Router:'
export const DNS_CHECK_OUTSIDE_SAID = 'Outside:'
export const DNS_CHECK_PARTLY = 'partly differed'
export const DNS_CHECK_MORE_DIFFERENCES = 'more differences are recorded. The newest 20 are in the results you can copy (Advanced view).'
export const DNS_CHECK_SAVE = 'Save settings'
export const DNS_CHECK_COPY = 'Copy the results'
export const DNS_CHECK_FINDING_LABEL = 'Raise a finding when the router keeps disagreeing'
export const DNS_CHECK_FINDING_HINT = 'When the router gives other addresses than the outside resolver on two checks in a row, the nightly report says so. Switch it on after you have seen the check catch a resolver that lies.'
export const DNS_CHECK_COPY_HINT = 'Copies the counts and any differences, to bring back after a week.'
export const DNS_CHECK_COPIED = 'Copied'
export const DNS_CHECK_COPY_FAILED = 'Copy failed'
export const SCAN_UNCONFINED_HINT = 'For development only.'
export const SCAN_UNCONFINED_DETAILS = 'Normally nmap is kept inside its own folder by the operating system, and refuses to run where that is not possible.'

// ---- Nearby: what devices say they are (mDNS and SSDP) ----

export const NEARBY_TITLE = 'Nearby'
export const NEARBY_SETTINGS_TITLE = 'Nearby devices'
export const NEARBY_HINT = 'Sends two small questions to the whole network and listens for the answers. Off until you turn it on.'
export const NEARBY_DETAILS = 'When you check, this computer sends two questions to every device on your network at once: one over mDNS ("which services do you offer?", the way printers and TVs announce themselves) and one over UPnP ("who are you?"). It then listens for about five seconds and reads the answers, and may read a short description page from a device that says where it is. Only the device type, services, port numbers and a cleaned name, maker and model are kept. Nothing else a device sends is stored, and nothing is ever sent to the internet. What a device says is only a claim: a device can say anything, so it is shown as "advertises as". Some routers and access points block these questions, and some devices stay quiet, so a device that does not answer is not gone. Off until you turn it on, and turning it on asks for your passphrase.'
export const NEARBY_CHECK_NOW = 'Check now'
export const NEARBY_CHECKING = 'Looking…'
export const NEARBY_OFF_BODY = 'Nearby is off. When it is on, this computer sends two small questions to everything on your network ("which services do you offer?" and "who are you?") and listens for a few seconds for the answers. Nothing is sent while it is off.'
export const NEARBY_TURN_ON = 'Turn it on in Settings'
export const NEARBY_NEVER = 'Nearby is on but has not looked yet. Press Check now.'
export const NEARBY_RUNNING = 'Looking… this takes a few seconds.'
export const NEARBY_NOTHING = 'Nothing answered. That does not mean nothing is there: some routers and access points block these questions, and some devices stay quiet.'
export const NEARBY_FAILED: Record<string, string> = {
  lan_off: 'Could not look: local network access is off in Guardrails. Turn it on in Settings, then check again.',
  no_interface: 'Could not look: no network connection inside the networks you allowed is up.',
  refused: 'Could not look: the system would not let this program send the questions.',
  unavailable: 'Nearby is not available on this system.',
}
export const NEARBY_READ_FAILED_TITLE = 'Nearby could not be read'
export const NEARBY_LOAD_FAILED = 'Failed to read what devices said about themselves.'
export const NEARBY_LOOK_FAILED = 'Failed to start a look.'
export const NEARBY_NO_MATCH = 'No device matches this filter.'
export const NEARBY_SILENCE_NOTE = 'A device that did not answer is not gone: some do not answer every time.'
export const NEARBY_ADVERTISES_AS = 'Advertises as'
export const NEARBY_FILTER_LABEL = 'Show nearby devices'
export const NEARBY_FILTERS: readonly NearbyFilter[] = ['all', 'attention', 'new', 'quiet']
export const NEARBY_FILTER_LABELS: Record<NearbyFilter, string> = { all: 'All', attention: 'Needs a look', new: 'New', quiet: 'Not heard' }
export const NEARBY_STATUS_LABELS: Record<NearbyStatus, string> = { attention: 'Needs a look', new: 'New', heard: 'Heard in the last look', quiet: 'Not heard in the last look' }
export const NEARBY_GROUP_TITLES: Record<NearbyStatus, string> = { attention: 'Needs a look', new: 'New', heard: 'Heard in the last look', quiet: 'Not heard in the last look' }
export const NEARBY_KIND_LABELS: Record<NearbyKind, string> = { printer: 'Printer', tv: 'TV or speaker', camera: 'Camera', computer: 'Computer or server', gateway: 'Internet gateway', other: 'Something else' }
export const NEARBY_KIND_ICONS: Record<NearbyKind, string> = { printer: 'printer', tv: 'tv', camera: 'camera', computer: 'computer', gateway: 'globe', other: 'device' }
export const NEARBY_NOT_LISTED = 'Not in your device list'
export const NEARBY_FIX = 'Fix'
export const NEARBY_CLOSE_DETAIL = 'Close details'
export const NEARBY_COPY = 'Copy the results'
export const NEARBY_COPY_HINT = 'Copies a short summary of what was heard, to bring back for review.'
export const NEARBY_COPIED = 'Copied.'
export const NEARBY_COPY_FAILED = 'Could not copy. Select and copy it by hand.'
export const NEARBY_SERVICE_NAMES: Record<string, string> = {
  '_ipp._tcp': 'Printing (IPP)', '_ipps._tcp': 'Printing (IPP)', '_printer._tcp': 'Printing', '_pdl-datastream._tcp': 'Printing', '_airplay._tcp': 'AirPlay',
  '_googlecast._tcp': 'Google Cast', '_raop._tcp': 'AirPlay audio', '_spotify-connect._tcp': 'Spotify Connect', '_rtsp._tcp': 'Video stream (RTSP)', '_ssh._tcp': 'SSH',
  '_smb._tcp': 'File sharing (SMB)', '_afpovertcp._tcp': 'File sharing (AFP)', '_http._tcp': 'Web page', '_https._tcp': 'Web page (secure)', '_workstation._tcp': 'Computer',
  '_companion-link._tcp': 'Apple device', '_homekit._tcp': 'HomeKit', '_hap._tcp': 'HomeKit',
}

// The Timeline card (dashboard, Network board): one timeline of what happened lately. Simple shows the latest few rows, Advanced a long list with each
// device's address.
export const ACTIVITY_TITLE = 'What happened lately'
/** The Network tab's cards (ADR-0070): sections of the overview, and the views one card switches between. */
export const OVERVIEW_CHANGES_TITLE = 'What changed'
export const OVERVIEW_ALL_ACTIVITY = 'All activity'
export const OVERVIEW_COVERAGE_TITLE = 'What is watching'
export const OVERVIEW_STANDING_PENDING = 'This fills in after the first audit has run.'
export const DEVICES_VIEW_LABEL = 'Which devices'
export const DEVICES_VIEW_OPTIONS: ChoiceOption[] = [
  { value: 'network', label: 'On your network' },
  { value: 'nearby', label: 'Nearby, not on your list' },
]
export const FINDINGS_VIEW_LABEL = 'How to read the findings'
export const FINDINGS_VIEW_OPTIONS: ChoiceOption[] = [
  { value: 'list', label: 'Findings' },
  { value: 'paths', label: 'Ways in' },
]
export const TRAFFIC_TRACE_TITLE = 'Trace a route'
export const ACTIVITY_LIMIT_SIMPLE = 20
export const ACTIVITY_LIMIT_ADVANCED = 100
export const ACTIVITY_FILTER_LABEL = 'Show activity'
export const ACTIVITY_FILTER_OPTIONS = [
  { value: 'all', label: 'All' },
  { value: 'devices', label: 'Devices' },
  { value: 'ports', label: 'Ports' },
  { value: 'findings', label: 'Findings' },
  { value: 'alerts', label: 'Alerts' },
]
/** Ports a person would know by name; any other port is shown as its number. */
export const PORT_NAMES: Record<number, string> = {
  21: 'FTP', 22: 'SSH', 23: 'Telnet', 25: 'mail', 53: 'DNS', 80: 'web', 110: 'POP3', 143: 'IMAP', 443: 'HTTPS', 445: 'file sharing',
  1433: 'SQL Server', 3306: 'MySQL', 3389: 'remote desktop', 5060: 'SIP', 5432: 'PostgreSQL', 5900: 'VNC', 6379: 'Redis', 8080: 'web',
}
/** How many of the busiest ports a row or the card names. */
export const ROUTER_PORTS_SHOWN = 3
export const ROUTER_FILTER_OPTION = { value: 'router', label: 'Router' }
export const ROUTER_CARD_TITLE = 'At the router'
export const ROUTER_CARD_LABEL = 'Refused today'
export const ROUTER_CARD_NOTE = 'Counted from the router\u2019s own log, which this program cannot check. These are attempts that reached your router from the internet side; if the router sits behind another device, the number says nothing about your public address. It is a figure to watch, never an alert.'
export const ROUTER_CARD_NO_PORTS = 'No port is named yet today.'
export const ROUTER_STAT_LABEL = 'Refused at the router'
export const ROUTER_STAT_CAPTION = 'attempts from the internet today'
export const ACTIVITY_LOAD_FAILED = 'The activity could not be read.'
export const ACTIVITY_EMPTY = 'Nothing has happened lately. New devices, changed ports, new findings and alerts show up here.'
export const ACTIVITY_EMPTY_FILTERED = 'Nothing of this kind has happened lately.'
export const ACTIVITY_SEE_ALL = 'See the timeline'
export const ACTIVITY_RELATED_TAG = 'Possibly related'
export const ACTIVITY_RELATED_NOTE = 'The timing is all the program can say; the two may be unrelated.'
export const TIMELINE_EXPLAIN_LABEL = 'Explain this week'
export const TIMELINE_EXPLAINING = 'Writing the summary'
export const TIMELINE_EXPLAIN_FAILED = 'The summary could not be written.'
export const TIMELINE_EXPLAIN_NOTHING = 'There is nothing from the last week to explain.'
export const TIMELINE_EXPLAIN_NOTE = 'Written by a model on this machine from the list of events only. It was not shown any device name or address, and it can be wrong.'
export const TIMELINE_EXPLAIN_HINT = 'Uses the audit workspace’s model, and only if that model runs on this machine.'

// Network · Settings · Ubuntu security data: Canonical's notices for this computer's release, which the audit compares the
// installed packages with.
export const UBUNTU_TITLE = 'Ubuntu security data'
export const UBUNTU_LOAD_FAILED = 'The Ubuntu security data could not be checked.'
export const UBUNTU_UPDATE_FAILED = 'The Ubuntu security data could not be updated.'
export const UBUNTU_CLEAR_FAILED = 'The Ubuntu security data could not be deleted.'
export const UBUNTU_UNSUPPORTED = 'This computer is not running Ubuntu, so there are no security notices to compare its packages with.'
export const UBUNTU_EMPTY = 'Not downloaded yet. With it, the audit can say which installed packages are behind a security fix.'
export const UBUNTU_SIZE = 'One download of about 1.3 MB from security-metadata.canonical.com, only when you press Update.'
export const UBUNTU_NOTE = 'Fixes that only an Ubuntu Pro subscription installs are not counted, so a package can be behind a fix this list does not show. A flaw that CISA lists as exploited makes the finding high.'
export const UBUNTU_ATTRIBUTION = 'Security notices © Canonical Ltd., from security-metadata.canonical.com. Canonical states no licence for this data; it is fetched once, kept on this computer and never sent anywhere.'
export const UBUNTU_OLD_DAYS = 14
export const UBUNTU_OLD_NOTE = 'This data is more than two weeks old, so newer fixes are missing. Update it.'

/** The Overview's attack paths card. */
export const ATTACK_PATHS_TITLE = 'Ways in that matter'
export const ATTACK_PATHS_NONE = 'No way in found that leads to this computer, your router or a device you marked as important.'
export const ATTACK_PATHS_MARK_HINT = 'A device you mark as important gets its own paths. Mark one on the Devices tab.'
export const ATTACK_PATHS_FIX_LABEL = 'The one fix'
export const DEVICE_MARK_IMPORTANT = 'Mark as important'
export const DEVICE_UNMARK_IMPORTANT = 'Not important'
export const DEVICE_IMPORTANT_NOTE = 'Marked as important.'

/** Network · Settings · Known-bad names. */
export const KNOWN_BAD_TITLE = 'Known-bad names'
export const KNOWN_BAD_LOAD_FAILED = 'The known-bad names could not be read.'
export const KNOWN_BAD_SAVE_FAILED = 'The address could not be saved.'
export const KNOWN_BAD_DOWNLOAD_FAILED = 'The list could not be downloaded.'
export const KNOWN_BAD_INTRO = 'Compares the names your devices ask for with abuse.ch\u2019s list of hosts that serve malware. The comparison happens on this computer; nothing a device asked for is sent anywhere. It needs a free abuse.ch account.'
export const KNOWN_BAD_LINK_LABEL = 'Get your list address at abuse.ch'
export const KNOWN_BAD_LINK_URL = 'https://urlhaus.abuse.ch/api/'
export const KNOWN_BAD_HOWTO = 'Sign in at abuse.ch, create an Auth-Key in your profile, then open the URLhaus API page while signed in. In the section "host file (domains only)" copy the address of the file. Paste it below. It contains your key, so it is kept encrypted and is never shown again.'
export const KNOWN_BAD_ADDRESS_LABEL = 'List address (from abuse.ch)'
export const KNOWN_BAD_ADDRESS_HINT = 'An https address on abuse.ch. Saving it asks for your passphrase.'
export const KNOWN_BAD_ADDRESS_SAVED = 'An address is saved.'
export const KNOWN_BAD_NO_ADDRESS = 'No address saved yet.'
export const knownBadLine = (count: number, since: string): string =>
  count > 0 ? `${count.toLocaleString('en-US')} malware host names held, downloaded ${since}.` : 'No list downloaded yet.'
export const KNOWN_BAD_SWITCH_NOTE = 'The comparison is off until you switch it on.'

// Settings · Network · Wi-Fi look-alikes.
export const WIFI_TITLE = 'Wi-Fi look-alikes'
export const WIFI_LOAD_FAILED = 'The Wi-Fi look-alikes setting could not be read.'
export const WIFI_HINT = 'Tells you when an access point uses your network\u2019s name from an address you have not confirmed, which is how a fake copy of your Wi-Fi catches devices.'
export const WIFI_DETAILS = 'It reads the list of networks this computer\u2019s own NetworkManager already hears, in a sandbox that cannot use the network, and, when the Radio stack is on, what Radio heard broadcasting your names. It never scans, connects or sends anything. This is the one list of your networks: Radio reads the names and the access points you confirm here. Only your own network\u2019s name and addresses are kept; other people\u2019s networks are not.'
export const WIFI_STEPS = [
  'Type your Wi-Fi network\u2019s name exactly as it appears on your devices, and add it.',
  'Press Look now. Every access point that uses the name is listed with its address.',
  'Tick the ones that are yours (the router, a mesh node, each band) and confirm them. From then on any other address using the name is reported.',
]
export const WIFI_NAME_LABEL = 'Network name'
export const WIFI_ADD = 'Add'
export const WIFI_LOOK = 'Look now'
export const WIFI_CONFIRM = 'These are mine'
export const WIFI_REMOVE = 'Stop watching'
export const WIFI_NONE_SEEN = 'No access point with this name was heard in the last look.'
export const WIFI_NOT_LOOKED = 'No look has been made yet.'
export const WIFI_UNCONFIRMED_NOTE = 'None of its access points is confirmed yet, so nothing is reported for this name.'
export const WIFI_HEARD_BY_RADIO = 'Heard by Radio'
export const WIFI_CONFIRMED_BEFORE = 'You confirmed it on the Radio page before'
export const wifiConfirmBefore = (n: number): string => `Confirm the ${n === 1 ? 'one' : n} you confirmed on the Radio page`
/** An access point's protection in words: "no security" for an open one. */
export const wifiSecurityWord = (security: string): string => (security === 'open' ? 'no security' : security.toUpperCase())
export const wifiSeenLine = (signal: number, security: string): string => `${signal}% signal \u00b7 ${security === 'open' ? 'no security' : security.toUpperCase()}`

// Network · Settings · Privileged helper.
export const HELPER_TITLE = 'Privileged helper'
export const HELPER_LOAD_FAILED = 'The privileged helper could not be read.'
export const HELPER_SAVE_FAILED = 'The change could not be saved.'
export const HELPER_WHAT = 'UDP scans and OS detection need a raw-packet permission the service deliberately does not have. A small separate helper, installed by you, runs just those scans for the service and nothing else.'
export const HELPER_NOT_INSTALLED = 'The helper is not installed on this computer.'
export const HELPER_INSTALL_STEP = 'To install it, run this on the computer that runs this app:'
export const HELPER_HELP = 'Details: docs/service_setup.md, "Privileged helper". The helper stays off until you turn an action on here.'
export const HELPER_COPY = 'Copy command'
export const HELPER_COPIED = 'Copied.'
export const HELPER_COPY_FAILED = 'Could not copy: select the command and copy it.'
export const HELPER_UNSUPPORTED = 'The privileged helper needs Linux with systemd, so it is not available on this computer.'
export const HELPER_ACTIONS_TITLE = 'Actions'
export const HELPER_ACTION_LABELS: Readonly<Record<string, { title: string; hint: string }>> = {
  scan_udp: { title: 'UDP scan', hint: 'Finds UDP services (DNS, SNMP, NTP) on one device.' },
  os_detect: { title: 'OS detection', hint: 'Guesses what kind of device it is.' },
  capture_host: { title: 'Traffic on this computer', hint: 'Listens for up to 60 seconds to this computer\'s own traffic and shows where it went. The Traffic tab uses it.' },
  capture_window: { title: 'Listen on this network', hint: 'Listens for up to 60 seconds for broadcast frames on this computer\'s link and counts them.' },
  radio_probe: { title: 'Read Wi-Fi adapters', hint: 'Asks the system what each Wi-Fi adapter can do. Sends nothing and listens to nothing.' },
  radio_listen: { title: 'Listen to nearby Wi-Fi', hint: 'Puts one USB Wi-Fi adapter in listen mode for up to 30 seconds and keeps frame headers only. Never the built-in card.' },
}
// The UDP ports the helper may scan (the catalogue's fixed list); the button asks for all of them.
export const HELPER_UDP_PORTS: readonly number[] = [53, 67, 69, 123, 137, 161, 500, 1900, 5353]
export const PROBE_RUNNING = 'Scanning. This can take a minute.'
export const PROBE_FAILED = 'The scan could not be run.'
export const PROBE_CLEAR = 'Clear'
export const PROBE_CLEAR_HINT = 'Forget this result and the finding made from it. A new scan replaces it as well.'
export const PROBE_CLEAR_FAILED = 'Could not clear the result.'
export const PROBE_NO_UDP = 'No UDP service answered.'
export const PROBE_NO_OS = 'No guess: the device did not give enough to go on.'
export const PROBE_OS_UNRELIABLE = 'This device showed no open port, so the scan had little to go on. Treat these guesses as unreliable.'
export const PROBE_UDP_FILTERED = 'no reply (open or blocked)'
export const PROBE_PASSPHRASE_NOTE = 'Asks for your passphrase each time.'
export const HELPER_ACTION_NOT_INSTALLED = 'Not in the helper\'s list: run the install command again.'
export const HELPER_RANGES_TITLE = 'What it may scan'
export const HELPER_RANGES_NONE_DECLARED = 'No scan range is declared yet, so nothing can be scanned. Declare one under "What may be scanned" above.'
export const HELPER_RANGES_ONLY = 'It scans only these ranges, declared under "What may be scanned" above; a change there applies at once.'
export const HELPER_PASSPHRASE_NOTE = 'Turning an action on needs your passphrase.'


// Network · Devices · Advanced: listen on this computer's link for up to 60 seconds (the helper's capture_window).
export const CAPTURE_TITLE = 'Listen on this network'
export const CAPTURE_BUTTON = 'Listen for 60 seconds'
export const CAPTURE_RUNNING = 'Listening. This takes up to a minute.'
export const CAPTURE_FAILED = 'The listen could not be run.'
export const CAPTURE_PASSPHRASE_NOTE = 'Asks for your passphrase each time.'
export const CAPTURE_SNAPSHOT_NOTE = 'This is a snapshot, not monitoring. It counts the broadcast and multicast frames this computer receives on its own link (address announcements, DHCP, device discovery). It sees nothing sent privately between other devices, and on Wi-Fi it cannot see their traffic at all. It sends nothing and keeps the first 64 bytes of each frame at most.'
export const CAPTURE_NEVER = 'No frames yet. Press the button to listen once.'
export const CAPTURE_STOPPED: Readonly<Record<string, string>> = {
  window: 'Ran the full time.',
  frame_limit: 'Stopped at the frame limit (4,096 frames) before the time was up.',
  cut: 'The run was cut off before it finished, so the numbers are partial.',
  interface_missing: 'The network interface was not found, so nothing was heard.',
  interface_down: 'The network interface is down, so nothing was heard.',
  socket_error: 'The listen stopped because of an error reading the link; the numbers are partial.',
  unsupported: 'This computer cannot listen this way (it needs Linux).',
}
export const CAPTURE_DHCP_NOTE = 'More than one DHCP source is worth a look (a router and a repeater can both answer); it is not proof of a problem.'
export const CAPTURE_CONFLICT_NOTE = (n: number): string => `${n} ${n === 1 ? 'address was' : 'addresses were'} announced by more than one device. Repeaters and bonded connections can do this on purpose.`
export const CAPTURE_CLAIMS_TITLE = (n: number): string => `Who announced an address (${n})`
export const CAPTURE_CLAIM_SELF = 'announced its own address'
export const CAPTURE_CLAIM_USED = 'was named as the sender of an address request'
export const CAPTURE_OFFNET_TAG = 'outside this network'
export const CAPTURE_OFFNET_NOTE = (n: number): string => `${n} ${n === 1 ? 'address was' : 'addresses were'} outside this network's own range. That usually means a device on another network (a separate VLAN or a guest network) is reaching this link. It is a reason to look at that device and at how the networks are separated, not proof of a problem.`
export const CAPTURE_COPIES = (n: number): string => `${n} of them copies of the same message`

/** The note on a device the router has not heard ask for a name: a fact with its harmless reasons, not a finding to accept. */
export const DEVICE_DNS_TAG = 'Not heard on router DNS'
export const DEVICE_DNS_NOTE =
  'The router has not heard this device ask it for a name in a day. A phone with Private DNS, a browser with secure DNS or a Chromecast does this on purpose, and so does a device the router does not log. It is only worth a look if this device should be using the router.'

// Network · Traffic: a look at this computer's own traffic for up to 60 seconds (the helper's capture_host, Constitution I.13).
export const TRAFFIC_TITLE = 'Traffic on this computer'
export const TRAFFIC_SUBTITLE = 'Listens for up to 60 seconds, only when you press the button, and shows where this computer\'s traffic went.'
export const TRAFFIC_BUTTON = 'Listen now'
export const TRAFFIC_RUNNING = 'Listening. This takes up to a minute.'
export const TRAFFIC_FAILED = 'The look could not be run.'
export const TRAFFIC_PASSPHRASE_NOTE = 'Asks for your passphrase each time.'
export const TRAFFIC_LOAD_FAILED = 'The last look could not be read.'
export const TRAFFIC_PRIVACY_NOTE =
  'This shows only the traffic to and from this computer. Names come from DNS answers and from the server name in a TLS handshake, and any device can make one up, so treat a name as a hint. Who runs a server, and the city it is used in, come from two public tables kept on this computer; a city is approximate. A route trace sends small probes towards one address and only when you press for it. Nothing in the traffic is kept except these totals.'
export const TRAFFIC_UNSUPPORTED = 'This computer cannot listen to its own traffic: the privileged helper needs Linux with systemd.'
export const TRAFFIC_NOT_INSTALLED = 'The privileged helper is not installed on this computer. Settings shows the one command that installs it.'
export const TRAFFIC_NOT_READY = (why: string): string => `The privileged helper is not ready: ${why}`
export const TRAFFIC_NOT_READY_FALLBACK = 'it is installed but not answering.'
export const TRAFFIC_ACTION_OFF = 'Listening to traffic is switched off. Turn on "Traffic on this computer" under Settings, in the helper card.'
export const TRAFFIC_ACTION_NOT_INSTALLED = 'The helper is installed but was not told about this action. Run the install command again from Settings, then switch the action on.'
export const TRAFFIC_OPEN_SETTINGS = 'Open Settings'
export const TRAFFIC_DESTINATIONS_TITLE = 'Where the data went'
export const TRAFFIC_KINDS_TITLE = 'What kind of traffic'
export const TRAFFIC_SERIES_TITLE = 'Over the window'
export const TRAFFIC_FLOWS_TITLE = 'Conversations'
export const TRAFFIC_OTHERS = (n: number): string => `${n} other ${n === 1 ? 'place' : 'places'}`
export const TRAFFIC_BUSIEST = (second: number, bytes: string): string => `busiest second: ${bytes} at 0:${String(second).padStart(2, '0')}`
export const TRAFFIC_COLUMNS = { destination: 'Destination', port: 'Port', kind: 'Kind', service: 'Service', sent: 'Sent', received: 'Received' } as const
export const TRAFFIC_KIND_LABELS: Readonly<Record<TrafficKindWord, string>> = {
  https: 'Web, encrypted (HTTPS)', http: 'Web, not encrypted (HTTP)', quic: 'Web and video (QUIC)', dns: 'Name lookups (DNS)', ssh: 'Remote login (SSH)',
  ntp: 'Clock (NTP)', discovery: 'Device discovery', icmp: 'Ping (ICMP)', tcp: 'Other (TCP)', udp: 'Other (UDP)',
}
export const TRAFFIC_KIND_SHORT: Readonly<Record<TrafficKindWord, string>> = {
  https: 'HTTPS', http: 'HTTP', quic: 'QUIC', dns: 'DNS', ssh: 'SSH', ntp: 'NTP', discovery: 'Discovery', icmp: 'Ping', tcp: 'TCP', udp: 'UDP',
}
export const TRAFFIC_STOPPED: Readonly<Record<string, string>> = {
  window: '',
  frame_limit: 'Stopped at the limit on how much one look keeps, before the time was up, so the figures are partial.',
  cut: 'The run was cut off before it finished, so the numbers are partial.',
  interface_missing: 'The network interface was not found, so nothing was heard.',
  interface_down: 'The network interface is down, so nothing was heard.',
  socket_error: 'The look stopped because of an error reading the link; the numbers are partial.',
  unsupported: 'This computer cannot listen this way (it needs Linux).',
}
export const TRAFFIC_DROPPED = (n: number): string => `${n} ${n === 1 ? 'frame was' : 'frames were'} dropped because they came too fast, so the figures are a little low.`
export const TRAFFIC_SAMPLED = (n: number): string => `Estimated: one ordinary frame in ${n} was counted, because there was too much traffic to keep every frame.`
export const TRAFFIC_ENCRYPTED_KINDS: readonly TrafficKindWord[] = ['https', 'quic']
export const TRAFFIC_DETAIL_CLOSE = 'Close'
export const TRAFFIC_DETAIL_ADDRESS = 'Address'
export const TRAFFIC_DETAIL_WHERE = { internet: 'On the internet', network: 'On this network' } as const
export const TRAFFIC_DETAIL_SHARE = (percent: number, bytes: string): string => `${bytes}, ${percent < 1 ? 'under 1' : percent}% of everything counted`
export const TRAFFIC_DETAIL_NO_FLOWS = 'The look kept no separate conversations for this place; it is counted in the list of places only.'
export const TRAFFIC_DETAIL_SCAN_TITLE = 'Look closer at this device'
export const TRAFFIC_DETAIL_SELF = 'this page'
export const TRAFFIC_DETAIL_NOT_A_DEVICE = 'This address is shared by many devices (broadcast or multicast), so there is no one device to scan.'
export const TRAFFIC_OPEN_PLACE = (label: string): string => `Show details for ${label}`
export const TRAFFIC_KIND_FILTER = (label: string): string => `Showing only ${label}.`
export const TRAFFIC_KIND_FILTER_CLEAR = 'Show all'
export const TRAFFIC_KIND_FILTER_NONE = 'No conversation of this kind was kept separately.'
export const TRAFFIC_KIND_PICK = (label: string): string => `Show only ${label} conversations`
export const TRAFFIC_SECOND_PICK = 'Pick a second'
export const TRAFFIC_SECOND_READOUT = (clock: string, bytes: string): string => `${clock}: ${bytes} in this second`
export const TRAFFIC_CHART_WIDTH = 960
export const TRAFFIC_CHART_HEIGHT = 140
export const TRAFFIC_STATUS_UNKNOWN = 'The state of the privileged helper could not be read, so listening cannot be offered now. Check that the server is running, then reload.'

/** How often the Traffic page asks whether a look it did not start (before a reload) has ended. */
export const TRAFFIC_FOLLOW_INTERVAL_MS = 3000

/** The deep check dialog's lines about the closer TLS look (testssl.sh); the dialog must say what will really be sent (Constitution II.3). */
export const DEEP_TLS_NMAP = 'On a service that speaks TLS: open about 60 connections in a row to list the TLS versions and ciphers it accepts. A fragile device can slow down or restart under that.'
export const DEEP_TLS_TESTSSL = 'On a service that speaks TLS (at most 3): testssl.sh opens a few hundred connections in a row, a minute or two for each, to list the TLS versions and weak ciphers it accepts. A fragile device can slow down or restart under that.'
export const DEEP_INSTALL_HINT = 'testssl.sh is not installed. It is optional and gives a closer look at encryption. To install it, run:'

/** "Check again": one finding's own check run again on its device. */
export const RECHECK_BUTTON = 'Check now'
export const RECHECK_BUSY = 'Checking…'
export const RECHECK_FAILED = 'It could not be checked.'
export const RECHECK_FIXED = 'Checked just now: the problem is gone. The next audit will confirm it.'
export const RECHECK_STILL_THERE = 'Checked just now: it is still there.'
export const RECHECK_COULD_NOT = 'It could not be checked just now, so nothing is recorded. '
export const RECHECK_VERIFIED = 'Checked again on'
export const RECHECK_VERIFIED_TAIL = 'and the problem was gone. The next audit will confirm it.'
export const FINDING_THERE_SINCE = 'First seen'
export const FINDING_CAME_BACK_ONCE = 'It came back once after it had gone away.'
export const FINDING_CAME_BACK_MANY = 'It has come back {n} times after going away.'

/** Footprint: what is visible about the operator's own domains and email addresses outside the network. */
export const FOOTPRINT_TITLE = 'Your domains and email addresses'
export const FOOTPRINT_INTRO = 'Watch a domain for new certificates, its expiry date and its mail-protection records, and an email address for known data breaches. Each look asks an outside service, only after you turn that service on below. Nothing here scans your network.'
export const FOOTPRINT_LOAD_FAILED = 'The footprint could not be read.'
export const FOOTPRINT_SAVE_FAILED = 'The change could not be saved.'
export const FOOTPRINT_CHECK_FAILED = 'It could not be checked.'
export const FOOTPRINT_NONE = 'Nothing is watched yet.'
export const FOOTPRINT_ADD_DOMAIN = 'Add a domain'
export const FOOTPRINT_ADD_EMAIL = 'Add an email address'
export const FOOTPRINT_DOMAIN_LABEL = 'Domain'
export const FOOTPRINT_EMAIL_LABEL = 'Email address'
export const FOOTPRINT_DOMAIN_PLACEHOLDER = 'example.com'
export const FOOTPRINT_EMAIL_PLACEHOLDER = 'name@example.com'
export const FOOTPRINT_REMOVE = 'Remove'
export const FOOTPRINT_CHECK_NOW = 'Check now'
export const FOOTPRINT_CHECKING = 'Checking…'
export const FOOTPRINT_SERVICES_TITLE = 'Outside services'
export const FOOTPRINT_SERVICES_HINT = 'Each service is off until you turn it on. This says what it learns.'
export const FOOTPRINT_KEY_LABEL = 'Breach service key'
export const FOOTPRINT_KEY_HINT = 'Your own key from the breach service. It is stored encrypted and never shown again.'
export const FOOTPRINT_KEY_SAVE = 'Save key'
export const FOOTPRINT_KEY_REMOVE = 'Remove key'
export const FOOTPRINT_KEY_SAVED = 'A key is saved.'
export const FOOTPRINT_KEY_MISSING = 'The breach check needs a key before it can look.'
export const FOOTPRINT_NOT_LOOKED = 'Not looked at yet.'
export const FOOTPRINT_STALE = 'The last look is old, so this is not known any more.'
export const FOOTPRINT_FREQUENCY_LABEL = 'How often'
export const FOOTPRINT_FREQUENCIES: readonly { value: 'manual' | 'daily' | 'weekly'; label: string }[] = [
  { value: 'manual', label: 'Only when I press Check now' },
  { value: 'daily', label: 'Daily' },
  { value: 'weekly', label: 'Weekly' },
]
export const FOOTPRINT_SERVICE_TITLES: Record<string, string> = {
  certificates: 'Certificates issued for a domain',
  expiry: 'Domain expiry date',
  mail_records: 'Mail-protection records (SPF and DMARC)',
  breaches: 'Data breaches for an address',
}
export const FOOTPRINT_CHECK_TITLES: Record<string, string> = {
  certificates: 'Certificates',
  expiry: 'Expiry',
  mail_records: 'Mail records',
  breaches: 'Breaches',
}

/** Standing: are we getting better? Every figure says where it comes from. */
export const STANDING_TITLE = 'Are we getting better?'
export const STANDING_NO_HISTORY = 'There is no history yet. It starts with the next audit and fills in as audits run.'
export const STANDING_SOURCE = 'Counted from the history this program keeps of each problem the audit finds. It started on'
export const STANDING_TOO_SHORT = 'There is less than two weeks of history, so there is no comparison yet.'
export const STANDING_NONE_OPEN = 'No problem is open that has a history.'
export const STANDING_TREND_WORDS: Record<'better' | 'worse' | 'same', string> = {
  better: 'Better: more problems went away than appeared.',
  worse: 'Worse: more problems appeared than went away.',
  same: 'About the same: as many appeared as went away.',
}

/** Who runs the servers the traffic went to: a public table of address ranges, downloaded once and looked up on this computer. */
export const DESTINATION_DATA_TITLE = 'Who runs each internet address'
export const DESTINATION_DATA_INTRO = 'Used by Network \u2192 Traffic: names the company behind each internet address and each router of a route trace (Cloudflare, your provider), and the country the address is registered in. The table is downloaded once; every lookup happens on this computer, so none of your destinations is sent anywhere.'
export const DESTINATION_DATA_NEEDS = 'Not downloaded yet. Until it is, internet addresses show without an operator or country.'
export const DESTINATION_DATA_SOURCE = (source: string): string => `Downloading asks ${source} for two files of address ranges (about 11 MB). It learns this computer\u2019s address and nothing about your traffic. It needs your passphrase.`
export const DESTINATION_DATA_HELD = (ranges: string, when: string): string => `${ranges} address ranges, downloaded ${when}.`
export const DESTINATION_DATA_DOWNLOAD = 'Download the table'
export const DESTINATION_DATA_REFRESH = 'Refresh the table'
export const DESTINATION_DATA_REMOVE = 'Remove the table'
export const DESTINATION_DATA_LOAD_FAILED = 'The table of address owners could not be read.'
export const DESTINATION_DATA_DOWNLOAD_FAILED = 'The table could not be downloaded. The one you had, if any, is still in use.'
export const DESTINATION_DATA_REMOVE_FAILED = 'The table could not be removed.'
/** A table older than this is said to be old: both are published monthly, and addresses move slowly, so three months is a gentle nudge. */
export const DESTINATION_DATA_OLD_DAYS = 90
export const DESTINATION_DATA_OLD = (months: number): string => `This table is about ${months} months old. Press Refresh to pick up changes; the one you have keeps working until then.`
export const DESTINATION_DATA_ACCURACY = 'The table says who an address is registered to, not where the machine stands: a company that serves from many countries shows one.'
/** The optional table of cities: large, kept on disk and searched there, so it costs disk and one download, not memory. */
export const DESTINATION_PLACES_TITLE = 'Where each internet address is used (optional)'
export const DESTINATION_PLACES_INTRO = 'Used by Network \u2192 Traffic: puts each internet address that has an operator, and each router of a route trace, in a city, and draws them on the map. Needs the table above. About 86 MB to download; it is kept on disk and searched there, so it uses almost no memory. Every lookup happens on this computer.'
export const DESTINATION_PLACES_NEEDS = 'Not downloaded yet. Until it is, addresses show the country they are registered in, and there is no map.'
export const DESTINATION_PLACES_SOURCE = (source: string): string => `Downloading asks ${source} for one file (about 86 MB). It learns this computer\u2019s address and nothing about your traffic. It needs your passphrase.`
export const DESTINATION_PLACES_ACCURACY = 'The city is where the table says an address is used, and it is approximate: a company\u2019s servers often show the city of the hub that serves them, not the machine.'
export const DESTINATION_PLACES_CREDIT = 'IP geolocation by DB-IP (db-ip.com), CC BY 4.0.'
export const DESTINATION_PLACES_LOAD_FAILED = 'The table of cities could not be read.'
/** What each table's card says, so one card draws both. The held line is the same for both. */
export const DESTINATION_TABLE_COPY: Readonly<Record<DestinationTable, { title: string; intro: string; needs: string; source: (s: string) => string; accuracy: string; credit?: string; prefix: string }>> = {
  owners: { title: DESTINATION_DATA_TITLE, intro: DESTINATION_DATA_INTRO, needs: DESTINATION_DATA_NEEDS, source: DESTINATION_DATA_SOURCE, accuracy: DESTINATION_DATA_ACCURACY, prefix: 'destination-data' },
  places: { title: DESTINATION_PLACES_TITLE, intro: DESTINATION_PLACES_INTRO, needs: DESTINATION_PLACES_NEEDS, source: DESTINATION_PLACES_SOURCE, accuracy: DESTINATION_PLACES_ACCURACY, credit: DESTINATION_PLACES_CREDIT, prefix: 'destination-places' },
}
export const TRAFFIC_WHERE_VIEWS_LABEL = 'Group the places'
export const TRAFFIC_WHERE_VIEW_LABELS: Readonly<Record<TrafficWhereView, string>> = { operators: 'Operators', countries: 'Countries' }
export const TRAFFIC_SUMMARY_STATS = { sent: 'Sent', received: 'Received', internet: 'To the internet', network: 'On this network' } as const
export const TRAFFIC_FLOWS_SHOWN = 12
export const TRAFFIC_FLOWS_MORE = (n: number): string => `Show ${n} more ${n === 1 ? 'conversation' : 'conversations'}`
export const TRAFFIC_FLOWS_FEWER = 'Show fewer'
export const TRAFFIC_FLOWS_KINDS_LABEL = 'Filter conversations by kind'
export const TRAFFIC_WHAT_TITLE = 'What kind of traffic'
export const TRAFFIC_WHAT_INTRO = 'The share of everything counted, by kind. Open Advanced to see each conversation.'
export const TRAFFIC_KINDS_LABEL = 'Share of the traffic by kind'
export const TRAFFIC_CONVERSATIONS_TITLE = 'Every conversation'
export const TRAFFIC_WHERE_OWNERS = 'By network operator'
export const TRAFFIC_WHERE_COUNTRIES = 'By country'
export const TRAFFIC_WHERE_UNKNOWN = 'Not in the table'
export const TRAFFIC_WHERE_NO_TABLE = 'This look was made without the table of address owners. Download it in Settings \u2192 Downloaded data, then listen again to see which companies and countries the traffic went to.'
export const TRAFFIC_WHERE_NOTHING = 'No internet address in this look is in the table.'
export const TRAFFIC_WHERE_OF_INTERNET = 'Shares are of the traffic to the internet.'
export const TRAFFIC_OWNER_LINE = (name: string, country: string): string => [name, country].filter(Boolean).join(' \u00b7 ')
export const TRAFFIC_DETAIL_OWNER = 'Run by'
export const TRAFFIC_DETAIL_ASN = (asn: number): string => `network AS${asn}`
export const TRAFFIC_DETAIL_NAME_FROM: Readonly<Record<'dns' | 'tls', string>> = {
  dns: 'Name from a DNS answer this computer received.',
  tls: 'Name from the TLS handshake this computer sent, which is the server name it asked this address for.',
}

/** Said on the Findings tab when a link names a finding that the latest report does not hold. */
export const FINDING_NOT_OPEN = 'That problem is not in the latest report any more. It may have been fixed, or marked as fine.'
/** The words of the links that lead to a finding or to a device's findings. */
export const FINDING_LINK_LABEL = (title: string): string => `Show ${title} in the findings`
export const DEVICE_PROBLEMS_LINK = (count: number): string => `${count} ${count === 1 ? 'problem' : 'problems'}`
export const DEVICE_PROBLEMS_LINK_LABEL = (name: string, count: number): string => `Show the ${count === 1 ? 'problem' : `${count} problems`} found on ${name}`
export const PROBLEMS_SEE_ALL = 'See all problems'

/** Network · Traffic, redesigned (plan network-traffic-view-redesign): one summary, a map, who it talked to, and the route to one address. */
export const TRAFFIC_HEADLINE = (seconds: number, sent: string, received: string): string => `In ${seconds} ${seconds === 1 ? 'second' : 'seconds'} this computer sent ${sent} and received ${received}.`
export const TRAFFIC_HEADLINE_QUIET = (seconds: number): string => `In ${seconds} ${seconds === 1 ? 'second' : 'seconds'} nothing was sent or received by this computer.`
export const TRAFFIC_HEADLINE_UNKNOWN = (seconds: number, total: string): string =>
  `In ${seconds} ${seconds === 1 ? 'second' : 'seconds'} ${total} was counted, but this computer could not tell which way it went. Listen again after the update; if this stays, the service cannot read this computer's addresses.`
export const TRAFFIC_REACH = (internet: string, network: string): string => `${internet} to the internet, ${network} on this network.`
export const TRAFFIC_ENCRYPTED = (percent: number): string => `${percent < 1 ? 'Under 1' : percent}% of it was encrypted web traffic.`
export const TRAFFIC_LOOKUPS = (n: number): string => `${n} ${n === 1 ? 'name was' : 'names were'} looked up.`
export const TRAFFIC_SELF_LINE = (bytes: string, percent: number): string =>
  `${bytes} (${percent < 1 ? 'under 1' : percent}%) was this program's own page and API, most of it likely your browser viewing this page. It is left out of the list below.`
export const TRAFFIC_ONLY_THIS = 'Only this computer\u2019s own traffic is seen: your phone and your other computers are not.'
export const TRAFFIC_TALK_TITLE = 'On this network'
export const TRAFFIC_TALK_GROUPS: Readonly<Record<'internet' | 'network' | 'shared', { title: string; empty: string }>> = {
  internet: { title: 'On the internet', empty: 'Nothing went to the internet in this look.' },
  network: { title: 'On this network', empty: 'No device on this network was talked to.' },
  shared: { title: 'Broadcast chatter', empty: '' },
}
export const TRAFFIC_TALK_SHARED_NOTE = 'Messages sent to every device at once (discovery, printers, casting). Usually noise.'
export const TRAFFIC_TALK_SHARE = (bytes: string, percent: number): string => `${bytes} \u00b7 ${percent < 1 ? 'under 1' : percent}%`
export const TRAFFIC_TALK_DIRECTION = (sent: string, received: string): string => `\u2191 ${sent}  \u2193 ${received}`
export const TRAFFIC_TALK_DIRECTION_LABEL = (sent: string, received: string): string => `sent ${sent}, received ${received}`
export const TRAFFIC_SERVED = (port: number, kind: string): string => (kind ? `${kind} to this computer :${port}` : `to this computer :${port}`)
export const TRAFFIC_TALK_NOTHING = 'Nothing but this page\u2019s own traffic was counted.'
export const TRAFFIC_USED_IN = (where: string): string => `used in ${where}`
export const TRAFFIC_REGISTERED_IN = (country: string): string => `registered in ${country}`
export const TRAFFIC_APPROXIMATE = '(approximate)'
export const TRAFFIC_MAP_TITLE = 'On the map'
export const TRAFFIC_MAP_LABEL = 'World map of where the internet traffic went'
export const TRAFFIC_MAP_NOTE = 'Each dot is the city the table puts an address in: approximate, and a big company\u2019s servers often show the city of the hub that serves them.'
export const TRAFFIC_MAP_ROUTE_NOTE = 'The line follows the routers of the open route trace that have a city, in order; it starts at the first one, not at this computer, whose place is not known.'
export const TRAFFIC_MAP_NO_CITIES = 'Download the table of where addresses are used to see the internet traffic on a map.'
export const TRAFFIC_MAP_OPEN_TABLES = 'Open Downloaded data'
export const TRAFFIC_TABLES_OPEN = 'Downloaded data'
export const TRAFFIC_TABLES_LINE = (owners: boolean, places: boolean): string =>
  owners && places ? 'Operator and city names are on.' : owners ? 'Operator names are on; cities and the map are off.' : 'Operator and city names are off, so internet addresses show as numbers.'
export const TRAFFIC_TABLES_ACTION = (all: boolean): string => (all ? 'Manage' : 'Turn on')
export const TRAFFIC_ADVANCED_TITLE = 'Details'
export const ROUTE_TITLE = 'Route from this computer'
export const ROUTE_BUTTON = 'Trace the route'
export const ROUTE_AGAIN = 'Trace again'
export const ROUTE_RUNNING = 'Tracing. Each step takes up to three seconds.'
export const ROUTE_EXPLAIN = 'Sends a few small probes towards this address, each allowed one more step than the last, and shows which router answered at each step. Asks for your passphrase.'
export const ROUTE_UNSUPPORTED = 'A route trace needs Linux; this computer cannot send the probes without privilege.'
export const ROUTE_LOAD_FAILED = 'The route traces could not be read.'
export const ROUTE_START_FAILED = 'The route trace could not be started.'
export const ROUTE_HOP_SILENT = 'no answer'
export const ROUTE_HOP_WHERE: Readonly<Record<'this_network' | 'provider_shared' | 'internet', string>> = {
  this_network: 'your network',
  provider_shared: 'your provider\u2019s shared network',
  internet: '',
}
export const ROUTE_HOP_TIME = (ms: string): string => `${ms} ms`
export const ROUTE_HOP_LOSS = (answered: number, sent: number): string => `${answered} of ${sent} answered`
export const ROUTE_REACHED = (steps: number): string => `Reached in ${steps} ${steps === 1 ? 'step' : 'steps'}.`
export const ROUTE_NOT_REACHED = 'The address itself did not answer. Many servers ignore these probes, so the route may still end there.'
export const ROUTE_SILENT_NOTE = 'Routers that do not answer are shown as \u201cno answer\u201d: many are set never to, and the traffic still passes through them.'
export const ROUTE_FAILED: Readonly<Record<'unsupported' | 'time_limit' | 'stopped' | 'probe_failed', string>> = {
  unsupported: ROUTE_UNSUPPORTED,
  time_limit: 'The trace stopped at its 90-second limit; the steps found so far are shown.',
  stopped: 'The trace stopped because the service stopped.',
  probe_failed: 'A probe could not be sent, so the trace stopped.',
}
export const ROUTE_POLL_MS = 1000
export const ROUTE_STEPS_LABEL = 'Steps of the route'

export const TRACE_CARD_TITLE = 'Trace a route'
export const TRACE_CARD_INTRO = 'See the routers between this computer and any internet address, with who runs each and where it is. Asks for your passphrase.'
export const TRACE_CARD_LABEL = 'Internet address'
export const TRACE_CARD_PLACEHOLDER = 'for example 1.1.1.1'
export const TRACE_CARD_ADDRESS_ONLY = 'An address, not a name: looking a name up would send a question of its own.'
export const TRACE_CARD_BUTTON = 'Trace'
export const TRACE_CARD_PRESETS_LABEL = 'Or pick one'
export const TRACE_CARD_PRESETS: readonly { label: string; address: string }[] = [
  { label: 'Cloudflare', address: '1.1.1.1' },
  { label: 'Google', address: '8.8.8.8' },
  { label: 'Quad9', address: '9.9.9.9' },
]
export const TRACE_CARD_PICK = (label: string, address: string): string => `Fill in ${label}, ${address}`
export const ROUTE_REPEAT_BUTTON = 'Measure 10 rounds'
export const ROUTE_REPEAT_EXPLAIN = 'Also sends one more probe to each router that answered, ten times over, to show how steady each one is. Takes about fifteen seconds.'
export const ROUTE_REPEAT_RUNNING = (done: number, total: number): string => `Measuring, round ${done} of ${total}`
export const ROUTE_STATS_COLUMNS = { answered: 'Answered', best: 'Best', average: 'Average', worst: 'Worst' } as const
export const ROUTE_SILENT_RUN = (n: number): string => `${n} steps with no answer`
export const ROUTE_SUMMARY = (steps: number, answered: number, ms: string | null): string =>
  `${steps} ${steps === 1 ? 'step' : 'steps'}, ${answered} answered${ms ? `, ${ms} ms to the last one` : ''}.`
export const ROUTE_PASSES_THROUGH = (places: string): string => `Passes through ${places}.`
export const ROUTE_MAP_TITLE = 'On the map'
export const ROUTE_STEPS_SHOWN = 'Show every step'
export const ROUTE_STEPS_FOLDED = 'Fold the silent steps'

export const LOOKUPS_OFF = 'The Phone-home watch is off, so no lookups are being kept.'
export const LOOKUPS_OPEN_SETTINGS = 'Open the switch'
export const LOOKUPS_LOAD_FAILED = 'The lookups could not be read.'
export const LOOKUPS_COUNT = (today: number, total: number): string => `${today} ${today === 1 ? 'name' : 'names'} today \u00b7 ${total} kept`
export const LOOKUPS_LAST = (when: string): string => `last lookup ${when}`
export const LOOKUPS_NO_NAMES = 'It has asked for no name since the watch began, though it is online. It probably uses a resolver of its own.'
export const LOOKUPS_SHOW_ALL = (n: number): string => `Show ${n} more`
export const LOOKUPS_FEWER = 'Show fewer'
export const LOOKUPS_FLAG_LABELS: Readonly<Record<'new_place' | 'beaconing' | 'known_bad' | 'encrypted_dns' | 'around_dns', string>> = {
  new_place: 'New place',
  beaconing: 'Regular calls',
  known_bad: 'Known malware host',
  encrypted_dns: 'Encrypted DNS',
  around_dns: 'Asks nothing',
}
export const LOOKUPS_FLAG_HELP: Readonly<Record<'new_place' | 'beaconing' | 'known_bad' | 'encrypted_dns' | 'around_dns', string>> = {
  new_place: 'A name it did not ask for in its first week.',
  beaconing: 'A new name it asks for at a steady beat.',
  known_bad: 'On abuse.ch\u2019s list of hosts that serve malware.',
  encrypted_dns: 'A public encrypted-DNS server: it may send its lookups there instead of to your router.',
  around_dns: 'It is online but asks your router for nothing.',
}

export const ROUTER_CONN_INTRO = 'Reads the router’s own list of open connections, once, when you press. It shows which device on this network connected to which place on the internet, with who runs it and where it is. It does not say how much was sent: the router does not count that.'
export const ROUTER_CONN_LOAD_FAILED = 'The router setup could not be read.'
export const ROUTER_CONN_FAILED = 'The router could not be read.'
export const ROUTER_CONN_STEPS: Readonly<Record<'target' | 'key' | 'trust' | 'ready', string>> = {
  target: 'Step 1 of 3: where the router is',
  key: 'Step 2 of 3: the key this program signs in with',
  trust: 'Step 3 of 3: trust the router’s own key',
  ready: 'Ready',
}
export const ROUTER_CONN_ADDRESS = 'Router address'
export const ROUTER_CONN_ADDRESS_HINT = 'An address on this network, such as 192.168.50.1. Add :port if SSH is not on 22.'
export const ROUTER_CONN_USER = 'Router user'
export const ROUTER_CONN_USER_HINT = 'The account you sign in to the router with.'
export const ROUTER_CONN_SAVE = 'Save'
export const ROUTER_CONN_KEY = 'Private key'
export const ROUTER_CONN_KEY_HINT = 'Make one just for this: ssh-keygen -t ed25519 -N "" -f router_key. Paste the contents of router_key here, and the contents of router_key.pub into the router’s Authorized Keys (Administration, System, with SSH on for the local network only). The key is stored encrypted and never shown again.'
export const ROUTER_CONN_KEY_SAVE = 'Save the key'
export const ROUTER_CONN_KEY_REMOVE = 'Remove the key'
export const ROUTER_CONN_CHECK = 'Check the router’s key'
export const ROUTER_CONN_CHECK_HINT = 'Asks the router for its SSH key without signing in. Compare the fingerprint with the one the router shows (on Asus routers, in the SSH settings) before you trust it.'
export const ROUTER_CONN_FINGERPRINT = (fp: string): string => `The router says its key is ${fp}`
export const ROUTER_CONN_TRUST = 'Trust this key'
export const ROUTER_CONN_TRUSTED = (fp: string): string => `Trusted router key ${fp}. A router that shows another key is refused.`
export const ROUTER_CONN_READ = 'Read the router now'
export const ROUTER_CONN_READING = 'Reading the router'
export const ROUTER_CONN_PASSPHRASE = 'Asks for your passphrase each time.'
export const ROUTER_CONN_CHANGE = 'Change the setup'
export const ROUTER_CONN_CHANGE_ADDRESS = 'Change the address or user'
export const ROUTER_CONN_NEVER = 'The router has not been read yet.'
export const ROUTER_CONN_WHEN = (when: string, lines: number, kept: number): string => `Read ${when}: ${lines} lines, ${kept} connections to the internet.`
export const ROUTER_CONN_TRUNCATED = 'The router’s list was longer than this program reads, so some connections are missing.'
export const ROUTER_CONN_COUNT = (n: number): string => `${n} ${n === 1 ? 'connection' : 'connections'}`
export const ROUTER_CONN_PLACES = (n: number): string => `${n} ${n === 1 ? 'place' : 'places'}`
// Network · Traffic by device: one list of devices, the map and the places of the picked one.
export const PLACES_THIS_COMPUTER = 'This computer'
export const PLACES_UNKNOWN_OWNER = 'Owner not known'
export const PLACES_NO_COUNTRY = 'No location'
export const PLACES_DEVICE_NAME = (address: string): string => `Device ${address}`
/** How many cities a company's "where" line names before it says how many more. */
export const PLACES_WHERE_SHOWN = 2
/** Decimal places of a point that join places into one dot: one city, one dot. */
export const PLACES_DOT_KEY_DIGITS = 1
export const DEVICE_RAIL_LABEL = 'Devices'
export const DEVICE_RAIL_FILTER_LABEL = 'Which devices to list'
export const DEVICE_RAIL_FIND_LABEL = 'Find a device'
export const DEVICE_RAIL_FIND = (n: number): string => `Find among ${n} devices`
export const DEVICE_RAIL_ALL = (n: number): string => `All ${n}`
export const DEVICE_RAIL_FLAGGED = (n: number): string => `Needs a look ${n}`
export const DEVICE_RAIL_SECTION_FLAGGED = (n: number): string => `Needs a look · ${n}`
export const DEVICE_RAIL_SECTION_OTHERS = (n: number): string => `On your network · ${n}`
export const DEVICE_RAIL_NONE = 'No device matches.'
export const DEVICE_RAIL_EMPTY_TITLE = 'No devices yet'
export const DEVICE_RAIL_EMPTY_BODY = 'On the Network page, Traffic tab, press Listen now to look at this computer, or read the router there. The devices appear here.'
export const DEVICE_RAIL_FLAG_LABEL = (name: string): string => `${name}: the watch raised a flag`
export const DEVICE_PICKER_OPEN = 'Change'
export const DEVICE_PICKER_CLOSE = 'Close'
export const DEVICE_SOURCE_LABELS = { host: 'Packets on this computer', router: 'The router’s table' } as const
export const DEVICE_STATS = { connections: 'Connections', bytes: 'Traffic', places: 'Places', companies: 'Companies', countries: 'Countries', fresh: 'New today' } as const
export const DEVICE_MEASURE_NOTE = {
  bytes: 'Dot size is bytes carried.',
  connections: 'Dot size is connections held. The router keeps no byte counts.',
} as const
export const DEVICE_MAP_FITS = 'The map fits the places shown. Cities are approximate.'
export const DEVICE_UNLOCATED = (n: number): string => `${n} ${n === 1 ? 'place has' : 'places have'} no location`
export const DEVICE_NO_PLACES = 'This device held no connection to the internet when it was read.'
export const DEVICE_NOT_READ = 'The router has not been read yet, so where this device connected is not known. What it asked for is below.'
export const GROUPS_BY_LABEL = 'Group places by'
export const GROUPS_BY_LABELS = { company: 'Company', country: 'Country' } as const
export const GROUPS_FILTER_ALL = (n: number): string => `All ${n}`
export const GROUPS_FILTER_UNLOCATED = (n: number): string => `No location ${n}`
export const GROUPS_SEARCH = 'Search company or address'
export const GROUPS_NONE = 'Nothing matches.'
export const GROUPS_OPEN = (title: string): string => `Open ${title}`
export const GROUPS_CLOSE = (title: string): string => `Close ${title}`
export const GROUPS_PLACES = (n: number): string => `${n} ${n === 1 ? 'place' : 'places'}`
export const GROUPS_WHERE_MORE = (n: number): string => `+${n}`
export const GROUP_DETAIL_EMPTY_TITLE = 'Pick a company or a dot'
export const GROUP_DETAIL_EMPTY_BODY = 'Its places appear here, each with a Route button. The map shows only what you pick.'
export const GROUP_DETAIL_CLEAR = 'Clear'
export const PLACE_ROUTE = 'Route'
export const PLACE_ROUTE_CLOSE = 'Hide route'
export const PLACE_ROUTE_LABEL = (address: string): string => `Route to ${address}`
export const PLACE_ROUTE_FROM_HERE = 'Routes are traced from this computer, not from the device.'
export const PLACE_NO_LOCATION = 'No location known'
export const PLACE_SHOW_MORE = (n: number): string => `Show ${n} more places`
export const PLACE_SHOW_FEWER = 'Show fewer places'
export const NAMES_TITLE = 'Names it asked for'
export const NAMES_NOTE = 'Lookups, not traffic: the router’s DNS log has names, not addresses or sizes.'
export const NAMES_NONE = 'Nothing asked yet.'
export const NAMES_UNKNOWN = 'The names it asked for appear once this device is in the Devices list.'
export const NAMES_SHOWN = 6
export const ROUTER_PANEL_TITLE = 'The router'
export const DEVICE_EMPTY_TITLE = 'No places'
export const GROUPS_FILTER_LABEL = 'Which places to list'
export const GROUPS_FILTER_NEW = (n: number): string => `New today ${n}`
export const GROUPS_NEW_CHIP = 'New today'
export const PLACE_NEW = 'New today'
export const ROUTER_CONN_WATCH_ON = 'Watching: a history is kept of where each device connects, and the nightly audit reads the router. New companies and countries show as New today.'
export const ROUTER_CONN_WATCH_OFF = 'No history yet. Switch on Router connections in Modules to mark what is new each day and to read the router in the nightly audit.'
export const ROUTER_CONN_WATCH_LINK = 'Open Modules'

// What Radio heard of a device over the air, said on the device's row (ADR-0061): one phrase beside "First seen", never a line of its own. The
// place words match Radio's "where in the house" (utils/radio/where.ts): the radar's outer rings are only "far", because your own devices two
// floors down sit on them too.
export const DEVICE_AIR_HEARD = (when: string): string => `heard over the air ${when}`
export const DEVICE_AIR_HEARD_LAST = "heard over the air in Radio's last listen"
export const DEVICE_AIR_NOT_HEARD = 'not heard over the air lately'
export const DEVICE_AIR_PAGE_LABEL = (name: string): string => `Open ${name} on the Radio page`
export const DEVICE_AIR_PLACE: Record<AirRing, string> = { room: 'near this computer', house: 'in the house', nearby: 'far from this computer', far: 'far from this computer' }
export const DEVICE_AIR_BAND: Record<AirBand, string> = { '2G': '2.4 GHz', '5G': '5 GHz', '6G': '6 GHz' }
export const DEVICE_AIR_MOVING = 'moving'
export const DEVICE_AIR_YOUR_WIFI = 'on your Wi-Fi'
export const DEVICE_AIR_KIND = (kind: string): string => `Radio thinks: ${kind}`
