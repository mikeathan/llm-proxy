package app

import (
	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/stack"
)

// What each module says about itself: what it watches, what it never does and where its results appear, one plain sentence each
// (stack.About), and the checks only it produces (stack.Module.Finds). The Modules tab, the Help and the "found by" line on a finding
// read these, so this is the only place the words are written. A module with no check of its own (it adds to others' findings, or
// shares a check with the audit's own scan) lists none.
var moduleAbout = map[string]stack.About{
	"presence": {
		Watches:  "Which devices are on the network, looked at every few minutes, and whether the router, or a device you marked important, now answers from a different hardware address.",
		Never:    "It sends nothing to the devices: it reads this computer's own list of neighbours.",
		ShowsUp:  "New devices and changed addresses on the Devices tab, in the nightly findings, as a message and on the bell.",
		Settings: true,
	},
	"ipv6_discovery": {
		Watches: "Devices that speak only IPv6, found with one echo on the local link.",
		Never:   "It stays on the local link and never reaches the internet.",
		ShowsUp: "On the Devices tab.",
	},
	"device_names": {
		Watches: "What each device calls itself, asked in the ordinary way.",
		Never:   "It sends only ordinary name questions to your own devices.",
		ShowsUp: "As names on the Devices tab.",
	},
	"wifi_lookalikes": {
		Watches:  "What this computer's Wi-Fi and, when it is on, the Radio stack hear, for one that uses your network's name from an access point you have not confirmed.",
		Never:    "It never scans, connects or sends anything: it reads NetworkManager's list in a sandbox that cannot use the network and Radio's report of your own names, and keeps only your own network's name and addresses.",
		ShowsUp:  "As a message and a bell entry at once, and as a finding in the nightly report.",
		Settings: true,
	},
	"nearby": {
		Watches: "What devices announce about themselves: names, services and kinds.",
		Never:   "It sends two small fixed messages to the local network and reads the answers; it does not sign in to anything.",
		ShowsUp: "On the Devices tab and in the findings.",
	},
	"router_log": {
		Watches:  "The router's own log: refused attempts, new devices, failed sign-ins to the router and Wi-Fi disconnects.",
		Never:    "It keeps no line of the log, only counts and fixed facts, because any device on the network can forge a line.",
		ShowsUp:  "As counts on the Overview, in the findings, and as a message and a bell entry for a burst.",
		Settings: true,
	},
	"decoys": {
		Watches:  "Fake services that nothing real uses, so any touch is a probe.",
		Never:    "They offer nothing real: each answers with a short fixed banner and closes.",
		ShowsUp:  "As a message at once, on the Timeline and in the findings.",
		Settings: true,
	},
	"phone_home": {
		Watches: "Which names each device asks the router for: a new place, a steady beat, a device that avoids the router's DNS, and one that asks for a public encrypted-DNS server.",
		Never:   "It sends nothing; names stay on this computer and are never sent to a model.",
		ShowsUp: "In the findings, and as a message for a new place or a beat.",
	},
	"router_connections": {
		Watches: "Which companies and countries each device connects to, read from the router once a night and when you press Read the router.",
		Never:   "It keeps no address and no connection, only company and country names with dates, and only this program's own code signs in to the router.",
		ShowsUp: "As new marks on the Traffic tab and as findings in the nightly report.",
	},
	"router_clients": {
		Watches: "Which of your devices the router lists as joined to its Wi-Fi, read at each presence look, so a phone that dozes and does not answer stays online.",
		Never:   "It keeps only when the router last listed each device you already have, never a guest, never a new device and never where in the house it is; only this program's own code signs in to the router.",
		ShowsUp: "As Online on the Devices tab.",
	},
	"known_bad": {
		Watches:  "The names devices ask for, compared with abuse.ch's list of hosts that serve malware.",
		Never:    "No name a device asked for is sent anywhere; only the list is downloaded, when you press Download.",
		ShowsUp:  "As a high finding and a message at once.",
		Settings: true,
	},
	"login_watch": {
		Watches: "Failed logins to this computer, counted from the system's own record.",
		Never:   "It reads no user name and no address, only how many and when.",
		ShowsUp: "As a message for a burst, and a finding in the nightly report.",
	},
	"scan_on_arrival": {
		Watches: "A new device, scanned once when it arrives.",
		Never:   "It scans only inside the network you allowed, and only once for each device.",
		ShowsUp: "As a message with what the scan found.",
	},
	"web_checks": {
		Watches: "The web pages and certificates of the devices the audit finds: 24 fixed pages, and one handshake with each secure service.",
		Never:   "It sends plain page requests and handshakes only, and never signs in or sends data.",
		ShowsUp: "As findings in the nightly report and in a deep check of one device.",
	},
	"ssh_login_checks": {
		Watches: "Which login methods each SSH server the audit finds allows, at most once a day for each device.",
		Never:   "It sends no password: it signs in with a made-up name, which the device logs as one failed sign-in.",
		ShowsUp: "As a finding when a server takes passwords, and as keys only or not checked on the device.",
	},
	"udp_probes": {
		Watches: "Whether each device the audit scans answers two fixed UDP questions: an SNMPv3 discovery on port 161 and a UPnP search on port 1900.",
		Never:   "It sends no community string and no password, only those two fixed datagrams, one device at a time, and only to addresses inside the range you chose to scan.",
		ShowsUp: "As findings in the nightly report. A device that does not answer is not counted as fixed. A device that only speaks SNMP v1 or v2c is missed.",
	},
	"outside_lookup": {
		Watches:  "Which of your ports the internet can reach, asked of a public service.",
		Never:    "It sends only the router's public address.",
		ShowsUp:  "As the Internet view and in the findings.",
		Settings: true,
	},
	"dns_check": {
		Watches:  "Whether the router answers honestly, compared with a public resolver.",
		Never:    "It only records, and a missing answer is never read as agreement.",
		ShowsUp:  "On the Settings tab under Router DNS check.",
		Settings: true,
	},
	"attack_paths": {
		Watches: "The findings, joined into the ways in that matter, each with the one fix.",
		Never:   "It sends nothing and changes nothing.",
		ShowsUp: "On the Findings tab and in the nightly report.",
	},
	"weekly_summary": {
		Watches: "The counts of the week: devices, findings and alerts.",
		Never:   "It names no device and no address.",
		ShowsUp: "As a message to your phone once a week.",
	},
	"mcp_servers": {
		Watches: "The MCP servers you list, and the tools each one offers.",
		Never:   "No server is contacted until you add one and switch it on, and a tool asks you first unless you set its server to Allow.",
		ShowsUp: "Under Tools on the Agents page, and as steps in a run.",
	},
	"http_sources": {
		Watches: "The addresses you save, each read with one GET when a chat or a panel asks, at most every 30 seconds, and a number you set a watch on, at most every 5 minutes.",
		Never:   "Nothing is read until you save a source. A key goes in a header, sealed, never in the address, and the model cannot change the request.",
		ShowsUp: "As tools the assistant can read without asking, in panels, and as a message to your connectors when a watched number crosses your line.",
	},
	"panels": {
		Watches: "The tools each saved panel names, called with the arguments you saved, while the panel is on screen.",
		Never:   "A panel only reads: it calls nothing you did not save with the passphrase, and shows what it gets as text. A widget runs in a closed frame with no network, and is given only the readings you saved it with.",
		ShowsUp: "As cards on the dashboard, and as a draft card when the assistant proposes one.",
	},
	"agent_activity": {
		Watches: "Refused tool calls, approvals and new destinations of the agents on this computer.",
		Never:   "It reads a record of what the agents did and does not stop them.",
		ShowsUp: "As messages and on the Agents page.",
	},
	"radio_sensors": {
		Watches: "The wireless adapters plugged into this computer, from the system's own records.",
		Never:   "It sends nothing and listens to nothing yet. With no adapter it does nothing at all.",
		ShowsUp: "On the Radio page.",
	},
	"reminders": {
		Watches:  "The reminders you set, here, in chat or from a connector.",
		Never:    "It sends your own words, unchanged: no model writes or rewrites a reminder when it fires.",
		ShowsUp:  "As a message on your connectors, in the web page, and on the Reminders card.",
		Settings: true,
	},
	"watches": {
		Watches:  "The feeds, pages and channels you add to a watch, on the interval you chose.",
		Never:    "It does not send a message itself, and it does not announce what was already there when you added a watch.",
		ShowsUp:  "In the Newsroom feed and, for a watch with a channel, as a message the core words and sends.",
		Settings: true,
	},
	"briefs": {
		Watches:  "The feeds and news searches of each topic you define, every few hours before an edition is due.",
		Never:    "It does not send a message itself, and it asks no model to write anything while it collects.",
		ShowsUp:  "In the Briefs tab of the Newsroom, as the headlines collected for each topic.",
		Settings: true,
	},
	"places_map": {
		Watches:  "Nothing by itself. It answers when you open the map or ask the assistant about places, and downloads only the areas you save.",
		Never:    "It never follows you: a position from your browser is forgotten after 30 minutes and never shown to a model, though the map, place and route services see which area, places and routes you look at.",
		ShowsUp:  "On the Around me tab of the dashboard, and as a map under an answer in the chat.",
		Settings: true,
	},
	"secrets_pass": {
		Watches: "Workspace files, each night, for credentials left in them.",
		Never:   "It never shows a secret, only the file and the kind.",
		ShowsUp: "As a finding and a message.",
	},
}

// moduleFinds are the checks only one module produces, so the finding can say what found it. A check the audit's own scan also makes
// (an expired certificate, which nmap's script reports too) is left out: switching the module off would not make it go away. The
// Presence check lists none for the same reason: the nightly audit refreshes the device list itself, so its findings appear with the
// module off.
var moduleFinds = map[string][]string{
	"presence":           {netaudit.CheckNewDevice, netaudit.CheckMACChanged, netaudit.CheckGatewayChanged, netaudit.CheckDuplicateMAC, netaudit.CheckDeviceMissing},
	"nearby":             {netaudit.CheckRogueGateway},
	"router_log":         {netaudit.CheckRouterSignInFailures, netaudit.CheckWifiDisconnectBurst, netaudit.CheckWifiDeviceDisconnects},
	"decoys":             {netaudit.CheckDecoyTouched},
	"phone_home":         {netaudit.CheckPhoneHomeNewPlace, netaudit.CheckPhoneHomeBeaconing, netaudit.CheckPhoneHomeEncryptedDNS},
	"known_bad":          {netaudit.CheckPhoneHomeKnownBad},
	"router_connections": {netaudit.CheckRouterNewCompany, netaudit.CheckRouterNewCountry},
	"login_watch":        {netaudit.CheckHostLoginFailures},
	"wifi_lookalikes":    {netaudit.CheckWifiLookalike},
	"web_checks":         {netaudit.CheckWebExposure, netaudit.CheckSelfSigned},
	"udp_probes":         {netaudit.CheckUDPService},
	"outside_lookup":     {netaudit.CheckInternetExposedPort},
	"dns_check":          {netaudit.CheckDNSRouterDiffers},
	// Radio's sensors offer a device's joins to networks that are not yours, by its tag (ADR-0061).
	"radio_sensors": {netaudit.CheckRadioJoinForeign},
}

// described fills in the words of each module.
func described(modules []stack.Module) []stack.Module {
	for i := range modules {
		modules[i].About = moduleAbout[modules[i].ID]
		modules[i].Finds = moduleFinds[modules[i].ID]
	}
	return modules
}
