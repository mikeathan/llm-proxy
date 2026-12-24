package stacksdk

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"
)

// Host is what the core hands a stack when it starts it: one adapter per port the manifest requires. A port the manifest did not
// require is nil.
type Host struct {
	Config    Config
	Events    Events
	Log       Logger
	DataDir   DataDir
	Guard     Guard
	Fetch     Fetch
	Gateway   Gateway
	Isolation Isolation
	// Privileged is the request channel to the privileged helper (ADR-0034); nil unless the manifest requires PortPrivileged.
	Privileged Privileged
	// ScopedGuard is the guarded dial that first applies the operator's declared scan scope; nil unless the manifest requires PortScopedGuard.
	ScopedGuard Guard
	// SecretScan is the core's look through the files agents wrote; nil unless the manifest requires PortSecretScan.
	SecretScan SecretScan
	// Vault is the core's keyed tags and sealed values; nil unless the manifest requires PortVault.
	Vault Vault
	// LAN is the core's inventory of the local network, as tags; nil unless the manifest requires PortLAN.
	LAN LAN
	// Mesh is the mesh router's list of joined devices, as tags; nil unless the manifest requires PortMeshClients.
	Mesh MeshClients
	// Networks is the owner's Wi-Fi networks from the core's one list, as names and tags; nil unless the manifest requires PortOwnNetworks.
	Networks OwnNetworks
	// Notify sends the owner's own text, unchanged, to the owner's connectors; nil unless the manifest requires PortNotify.
	Notify Notify
	// Schedule evaluates cron expressions with the service's one grammar; nil unless the manifest requires PortSchedule.
	Schedule Schedule
	// HTTP gives a guarded HTTP client for a long-lived exchange; nil unless the manifest requires PortHTTP.
	HTTP HTTP
	// Model asks the core for one model answer; nil unless the manifest requires PortModel.
	Model Model
	// Notice hands the core a structured notice to word and send; nil unless the manifest requires PortNotice.
	Notice Notice
	// Home reads the core's fixed facts about the home network and radio, as counts and the core's own words; nil unless the manifest requires PortHome.
	Home Home
	// Day reads the owner's own reminders for one day, as a time and the owner's own words; nil unless the manifest requires PortDay.
	Day Day
	// Weather reads the next hours of the owner's weather, as plain values; nil unless the manifest requires PortWeather.
	Weather Weather
	// Machine reads this computer's resource use now, as numbers only; nil unless the manifest requires PortMachine.
	Machine Machine
	// Script runs a saved transform in the core's jail; nil unless the manifest requires PortScript.
	Script Script
	// FollowUp tells the core a follow-up timer is due, by id; nil unless the manifest requires PortFollowUp.
	FollowUp FollowUp
}

// Stack is what a stack package implements. It is called through this interface, in process, with plain data.
type Stack interface {
	Manifest() Manifest
	// Start runs the stack's background work under ctx until ctx ends or Stop is called.
	Start(ctx context.Context, h Host) error
	Stop(ctx context.Context) error
	// ConfigChanged tells the stack its settings document changed; it re-reads it through Host.Config.
	ConfigChanged(ctx context.Context) error
	// Status reports, for each module that runs background work, whether it is switched on, when it last ran and what stopped it. The core
	// reads it for the modules screen and the stalled-monitor view; a stack with no such module returns nothing.
	Status(ctx context.Context) ([]ModuleStatus, error)
	// CallTool runs the declared tool with JSON arguments and returns JSON. Failures are an *Error.
	CallTool(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error)
	// Findings returns what the stack offers for the nightly report, pulled by the core when it builds one (ADR-0036). It must be quick and
	// must not send anything: it reads what the stack already kept. A stack with nothing to offer returns nothing.
	Findings(ctx context.Context) ([]StackFinding, error)
	// Handle answers one request on a route the manifest declares. A failure the caller should see as a refusal is an *Error; the Response
	// carries every ordinary answer, including a 4xx.
	Handle(ctx context.Context, req Request) (Response, error)
}

// The kinds of observation a stack may list in Manifest.Observes. A refusal and an approval come from the agents' tool calls; a fetch is a
// tool call that fetched a web page.
const (
	ObservedRefused  = "tool_refused"
	ObservedApproval = "approval_asked"
	ObservedFetch    = "fetch"
)

// Observation is one thing the service saw an agent do. The tool, automation and host are names the core already vetted as plain tokens; the
// workspace is the id the service made. It has no arguments, no URL path or query, no error text and no model words: the core keeps those out
// before it pushes. Its fields are about agents; a stack that listens to something else declares its own kinds and the fields it needs.
type Observation struct {
	Kind string `json:"kind"`
	// Workspace is the workspace's id, as the service made it (not vetted: the record has always kept it as it was).
	Workspace string `json:"workspace"`
	// Automation names the automation of the run; empty for a chat.
	Automation string `json:"automation,omitempty"`
	// Unattended is true when an automation ran it, with nobody there to be told.
	Unattended bool `json:"unattended,omitempty"`
	// Tool is the tool's name (a refusal or an approval); Host the host of a fetch.
	Tool string `json:"tool,omitempty"`
	Host string `json:"host,omitempty"`
}

// Observer is implemented by a stack that takes in what the service sees (Manifest.Observes). The core pushes each observation as it happens, on
// the goroutine that saw it, so Observe must never block: a stack queues the observation and returns, and counts one it dropped.
type Observer interface {
	Observe(o Observation)
}

// SecretHit is one place an agent left what looks like a credential: the workspace, the workspace-relative path, and the kind of secret in
// fixed words. The secret itself never crosses the port.
type SecretHit struct {
	Workspace string `json:"workspace"`
	Where     string `json:"where"`
	Kind      string `json:"kind"`
}

// SecretScan asks the core to look through the files agents wrote in every workspace for credentials. The core keeps the folder walk, the size
// and file-count bounds and the secret shapes; what comes back is places and kinds only. A failure is an *Error.
type SecretScan interface {
	Scan(ctx context.Context) ([]SecretHit, error)
}

// MaxVaultPurpose and MaxVaultBytes bound what crosses the vault: a purpose is a short plain token and a value is a small identifier or a
// short label, never a document.
const (
	MaxVaultPurpose = 32
	MaxVaultBytes   = 4096
)

// Vault gives a stack tags and sealed values for data it must keep about people or things it does not own. The key never crosses the port: the
// core derives a subkey for each purpose from its master key, so one purpose's tags cannot be matched to another's. Failures are an *Error:
// CodeInvalid for a purpose that is not a clean token or a value that is empty or too large, CodeDenied for a sealed value that does not open
// (altered, or from before the key was rotated), CodeUnavailable when the core has no key yet.
type Vault interface {
	// Tag returns the same bytes for the same purpose and value for as long as the purpose's key lives, and a value that cannot be turned back
	// into the input. Rotating the purpose's key makes every old tag stop matching.
	Tag(ctx context.Context, purpose string, value []byte) ([]byte, error)
	// Seal returns the value encrypted so that only Open can read it; the result differs on every call.
	Seal(ctx context.Context, purpose string, value []byte) ([]byte, error)
	// Open returns what Seal sealed for the same purpose.
	Open(ctx context.Context, purpose string, sealed []byte) ([]byte, error)
}

// LANDevice is one device the core knows on the local network. Tag is the vault's tag of its hardware address under the purpose the stack asked
// for, so it equals the tag the stack makes of the same address and nothing else; the address itself never crosses. Name is what the operator
// called it (shown on screen only: never in a finding, a prompt or a message). Router is set for the gateway and for the addresses next to it
// (Offset is how far: 0 is the gateway's own), which is where a router's Wi-Fi radios usually sit. Presence is what the core's presence check
// says of the device now (empty for the router's neighbouring addresses).
type LANDevice struct {
	Tag        []byte
	Name       string
	Router     bool
	Offset     int
	Randomized bool
	Presence   LANPresence
}

// LANPresence is whether the network sees a device now. The core says online or away only while its presence check is on and has looked
// lately; otherwise it says nothing (PresenceUnknown), which is never to be read as away.
type LANPresence string

// The presence of a device on the network.
const (
	PresenceUnknown LANPresence = ""
	PresenceOnline  LANPresence = "online"
	PresenceAway    LANPresence = "away"
)

// Valid says whether p is one of the presences above.
func (p LANPresence) Valid() bool {
	return p == PresenceUnknown || p == PresenceOnline || p == PresenceAway
}

// LAN answers which devices the core knows on the local network, as tags under purpose (the same rules as Vault.Tag). The answer is bounded by
// the inventory, and empty when there is none. Failures are an *Error: CodeInvalid for a bad purpose, CodeUnavailable when the core has no key.
type LAN interface {
	Devices(ctx context.Context, purpose string) ([]LANDevice, error)
}

// MeshDevice is one device joined to a box of the owner's mesh router. Box is the box's own tag; BoxName is the operator's name for the box on
// the network page, empty when there is none; Main says the box is the network's gateway. Band is "2G", "5G" or "6G"; Guest says the guest
// network; RSSI is the box's signal of the device in dBm.
type MeshDevice struct {
	Tag     []byte
	Box     []byte
	BoxName string
	Main    bool
	Band    string
	Guest   bool
	RSSI    int
}

// MeshView is the latest list the core read, with when it read it.
type MeshView struct {
	At      time.Time
	Devices []MeshDevice
}

// MeshClients answers the mesh router's latest list of joined devices as tags under purpose (the same rules as Vault.Tag). Asking may cause a
// read of the router; the core reads at most once every 30 seconds however often it is asked and answers its last list in between. Failures are
// an *Error: CodeUnavailable when the router is not set up or could not be read.
type MeshClients interface {
	Clients(ctx context.Context, purpose string) (MeshView, error)
}

// OwnNetwork is one of the owner's Wi-Fi network names from the core's one list (ADR-0063), with the tags of the access points the owner
// confirmed for it on the Network page, made under the purpose the stack asked for. The names are the owner's own words; no address crosses.
type OwnNetwork struct {
	Name      string
	Confirmed [][]byte
}

// MaxOwnNetworks bounds one answer of the ownnetworks port.
const MaxOwnNetworks = 8

// OwnNetworks answers the owner's Wi-Fi networks from the core's one list: the names the owner watches and, as tags under purpose (the same
// rules as Vault.Tag), the access points the owner confirmed. A stack proposes and reports access points against it, and never keeps a list of
// its own (ADR-0063). Failures are an *Error: CodeInvalid for a bad purpose, CodeUnavailable when the core has no key.
type OwnNetworks interface {
	Networks(ctx context.Context, purpose string) ([]OwnNetwork, error)
}

// MaxAirFacts bounds the devices one air report carries; the core reads no more.
const MaxAirFacts = 1024

// The fixed words an air fact may carry. The core drops a value outside these lists.
var (
	// AirBands are the Wi-Fi bands a device can be heard on.
	AirBands = []string{"2G", "5G", "6G"}
	// AirRings are how far a device is estimated to be from the sensor, nearest first (an estimate with its uncertainty, never a fact).
	AirRings = []string{"room", "house", "nearby", "far"}
	// AirKinds are what a device is, from the stack's evidence ladder.
	AirKinds = []string{"router", "phone", "computer", "tv", "speaker", "smart_home", "camera", "wearable", "printer", "console", "unknown"}
)

// AirFact is what a sensing stack heard of one device of the network inventory, as fixed values: no name, no address and nothing a frame said.
// Tag is the tag the core gave the device through the lan port. Heard is when it was last heard (zero when it was not heard in the stack's
// window); Band and Ring are from AirBands and AirRings (empty when not known); Moving says its signal moved a lot lately; OnYourWiFi says it
// exchanged frames with one of the owner's confirmed access points; Kind is from AirKinds.
type AirFact struct {
	Tag        []byte    `json:"tag"`
	Heard      time.Time `json:"heard,omitzero"`
	Band       string    `json:"band,omitempty"`
	Ring       string    `json:"ring,omitempty"`
	Moving     bool      `json:"moving,omitempty"`
	OnYourWiFi bool      `json:"on_your_wifi,omitempty"`
	Kind       string    `json:"kind,omitempty"`
}

// AirReport is a sensing stack's answer about the devices of the network inventory. Listened says it finished a listening cycle in the last
// day (LastCycle is when the latest ended), and Bands the bands it listened on: without them, a device not heard is unknown, never away.
type AirReport struct {
	Listened  bool      `json:"listened"`
	LastCycle time.Time `json:"last_cycle,omitzero"`
	Bands     []string  `json:"bands,omitempty"`
	Devices   []AirFact `json:"devices"`
	// APs are the access points the stack heard lately broadcasting one of the names the ownnetworks port gave (ADR-0063), so the core's one
	// look-alike check can judge them with its own; at most MaxAirAPs.
	APs []AirAP `json:"aps,omitempty"`
}

// MaxAirAPs bounds the access points one air report carries; the core reads no more.
const MaxAirAPs = 64

// AirSecurity are the protections an access point can announce. The core drops a value outside this list.
var AirSecurity = []string{"open", "wep", "wpa", "wpa2", "wpa3", "wpa2_wpa3", "owe"}

// AirAP is one access point heard broadcasting one of the owner's network names. Name must be one the ownnetworks port gave, byte for byte; Tag
// is the access point's hardware address tagged, and Sealed the same address sealed, both under the purpose the stack asked the ownnetworks
// port for. The core opens Sealed only under a purpose it handed out, checks it is one unicast hardware address whose tag is Tag, and drops the
// entry otherwise: an address crosses only for an access point that uses the owner's own name, so the owner can confirm it, and a stack can
// never add to the list of confirmed ones. Heard is when it was last heard; Security is from AirSecurity. ConfirmedBefore says the owner
// confirmed it on the Radio page before the lists were one: the core shows it so, and never treats it as confirmed.
type AirAP struct {
	Name            string    `json:"name"`
	Tag             []byte    `json:"tag"`
	Sealed          []byte    `json:"sealed"`
	Security        string    `json:"security,omitempty"`
	Channel         int       `json:"channel,omitempty"`
	Heard           time.Time `json:"heard"`
	ConfirmedBefore bool      `json:"confirmed_before,omitempty"`
}

// AirReporter is implemented by a stack that declares Manifest.ReportsAir (ADR-0061). The core pulls it to show what the air says of the devices
// on the Network page: it must be quick, must not send and must read only what the stack already kept. Its tags are made under a purpose the
// stack asked the lan port for, so the core can match them to its inventory and nothing else; the core drops a tag of any other device.
type AirReporter interface {
	Air(ctx context.Context) (AirReport, error)
}

// StorageUse is how much of its data folder one file of a stack uses and the most it may use. It is counts and a time only, no names of
// what is inside, so the data management page can show it for every stack the same way.
type StorageUse struct {
	// File is a file the manifest lists in Storage.
	File string `json:"file"`
	// Bytes is its size now; CapBytes the most the stack lets it reach (zero when the stack sets no cap).
	Bytes    int64 `json:"bytes"`
	CapBytes int64 `json:"cap_bytes,omitempty"`
	// Rows is how many records it holds (zero when it is not a table of records).
	Rows int `json:"rows,omitempty"`
	// Oldest is the time of the oldest record, zero when there is none; KeepFor how long the stack keeps a record before it removes it.
	Oldest  time.Time     `json:"oldest,omitempty"`
	KeepFor time.Duration `json:"keep_for,omitempty"`
}

// StorageReporter is implemented by a stack that keeps data (Manifest.Storage). The core asks it for the data management page. It must be quick
// and must not write.
type StorageReporter interface {
	StorageUse(ctx context.Context) ([]StorageUse, error)
}

// EventAlert is the Event type of an alert. Its Data is an Alert; the core words it from its own table for ID and sends it to the operator.
const EventAlert = "alert"

// Alert is what a stack publishes when the operator should be told: an id from the stack's fixed list, and the vetted tokens it is about. The
// core drops an id it does not know and words the rest, so no sentence is built from text the stack kept.
type Alert struct {
	ID         string `json:"id"`
	Workspace  string `json:"workspace,omitempty"`
	Automation string `json:"automation,omitempty"`
	Tool       string `json:"tool,omitempty"`
	Host       string `json:"host,omitempty"`
	// Count is how many places or entries the alert is about (the secrets alert).
	Count int `json:"count,omitempty"`
	// Hours is how many hours are left of what the alert is about (a Radio watch that is ending or stopped early).
	Hours int `json:"hours,omitempty"`
}

// ModuleStatus is what one module's background work has done. Problem is a fixed phrase (never text from the network), or empty.
type ModuleStatus struct {
	ID string `json:"id"`
	// Enabled is true while the module is on and has something to do.
	Enabled bool `json:"enabled"`
	// Every is how often a cycle should run (zero when it does not run on an interval).
	Every   time.Duration `json:"every,omitempty"`
	LastRun time.Time     `json:"last_run,omitempty"`
	Problem string        `json:"problem,omitempty"`
	// Recent is what the module did over the last 24 hours, in counts only (ADR-0049); the zero value when it did nothing in that time or
	// keeps no tally. It has no free text: the core words it from its own table, so nothing a device or a resolver sent can reach a report
	// through it.
	Recent Tally `json:"recent,omitzero"`
}

// Tally is what a module's background work did over a period: how many times it looked, how many looks found something worth a second
// look, and how many could not be judged (the other side gave no usable answer). Counts only.
type Tally struct {
	Done    int `json:"done"`
	Flagged int `json:"flagged"`
	Unclear int `json:"unclear"`
}

// StackFinding is one finding a stack offers (ADR-0036). It is typed fields only, with no free-text field: the core words the finding
// from its own table for ID, so nothing a device or a resolver sent can reach the report. The core drops a finding whose ID the module
// did not declare in ModuleSpec.Finds, whose Subject is not a device it scanned, or whose Names are not host names.
type StackFinding struct {
	ID string `json:"id"`
	// Subject is the device the finding is about.
	Subject netip.Addr `json:"subject"`
	// Device is the device the finding is about as the tag the lan port gave it, for a stack that knows devices only by tag (ADR-0061); the core
	// maps it to the inventory device's address, or drops the finding. A finding gives Subject or Device, not both.
	Device []byte `json:"device,omitempty"`
	// Count is how many times, or in a row, the stack saw it.
	Count int `json:"count,omitempty"`
	// Names are host names the operator chose to watch.
	Names []string `json:"names,omitempty"`
	// Since is when it was first seen in this run of sightings.
	Since time.Time `json:"since,omitempty"`
}

// MaxLookAddrs bounds how many addresses one Look request carries; the core sends no more and a stack refuses more.
const MaxLookAddrs = 1024

// Pair is a device address and a port, as typed numbers: the answer to "which of these did you ask, and which answered".
type Pair struct {
	Addr netip.Addr `json:"addr"`
	Port int        `json:"port"`
}

// LookRequest asks a sensor module to look at the devices the nightly scan found. The addresses are those the core already judged
// worth asking (live, scanned, IPv4); the stack asks no other.
type LookRequest struct {
	// Module is the id of a module the manifest lists in Looks.
	Module string       `json:"module"`
	Addrs  []netip.Addr `json:"addrs"`
}

// LookResult is what a sensor learned, as typed pairs and nothing a device said. Asked is every pair the stack sent a question to, and Answered
// those that replied in the expected form; a pair asked and not answered is unknown, never fixed.
type LookResult struct {
	Asked    []Pair `json:"asked"`
	Answered []Pair `json:"answered"`
}

// Looker is implemented by a stack with a sensor module (Manifest.Looks). Unlike Findings it sends: it asks devices through the host's
// ScopedGuard during the nightly report. It is separate from Stack so a stack with no sensor implements nothing extra. A failure is an *Error.
type Looker interface {
	Look(ctx context.Context, req LookRequest) (LookResult, error)
}

// The bounds of a web sensor's request, held by the host and by the stack alike.
const (
	// MaxWebTargets is how many web services one request names.
	MaxWebTargets = 64
	// MaxLookSeconds is the longest time limit a request may ask for.
	MaxLookSeconds = 900
)

// WebTarget is one web service on one device: an address the core has already checked against the declared scan scope, a port, and whether
// it speaks TLS.
type WebTarget struct {
	Addr netip.Addr `json:"addr"`
	Port int        `json:"port"`
	TLS  bool       `json:"tls,omitempty"`
}

// WebRequest asks a web sensor module to look at web services. LimitSeconds ends the run: what was found by then comes back with Partial set.
type WebRequest struct {
	// Module is the id of a module the manifest lists in Looks.
	Module       string      `json:"module"`
	Targets      []WebTarget `json:"targets"`
	LimitSeconds int         `json:"limit_seconds"`
}

// WebHit is one fixed check that matched on one service. ID is a check id from the stack's fixed list; the core owns the words and the
// severity for each id and drops an id it does not know, so nothing a device said reaches a finding.
type WebHit struct {
	Addr netip.Addr `json:"addr"`
	Port int        `json:"port"`
	ID   string     `json:"id"`
}

// WebResult is what a run of the plain web checks found and whether its time limit ended it before every service was asked.
type WebResult struct {
	Hits    []WebHit `json:"hits"`
	Partial bool     `json:"partial,omitempty"`
}

// CertFact is what one secure service showed in a handshake: the dates of the certificate it presented, whether it signed itself, and the
// protocol versions older than 1.2 that it accepted, as the numbers the TLS standard gives them (0x0301 is 1.0). The certificate's own text is
// never read out.
type CertFact struct {
	Addr        netip.Addr `json:"addr"`
	Port        int        `json:"port"`
	NotBefore   time.Time  `json:"not_before"`
	NotAfter    time.Time  `json:"not_after"`
	SelfSigned  bool       `json:"self_signed,omitempty"`
	OldVersions []uint16   `json:"old_versions,omitempty"`
}

// CertResult is what a run of the handshakes found and whether its time limit ended it before every service was asked.
type CertResult struct {
	Facts   []CertFact `json:"facts"`
	Partial bool       `json:"partial,omitempty"`
}

// WebLooker is implemented by a stack with a web sensor module (Manifest.Looks). Like Looker it sends, through the host's ScopedGuard only.
// LookWeb makes the fixed plain GET requests; LookCertificates makes the handshakes with the secure services among the targets. A failure
// is an *Error.
type WebLooker interface {
	LookWeb(ctx context.Context, req WebRequest) (WebResult, error)
	LookCertificates(ctx context.Context, req WebRequest) (CertResult, error)
}

// MaxRouterMappings bounds how many forwarded ports one router answer carries; the host drops what comes beyond it.
const MaxRouterMappings = 64

// RouterRequest asks a router sensor module to look at the router at Gateway: whether it answers UPnP, which ports it forwards, and, when
// WantAddress is set, the address of its internet side. The core has already checked Gateway against the declared scan scope.
type RouterRequest struct {
	// Module is the id of a module the manifest lists in Looks.
	Module  string     `json:"module"`
	Gateway netip.Addr `json:"gateway"`
	// WantAddress asks for the router's own statement of its internet address. The core sets it only when the operator switched the outside
	// lookup on, so a router is not asked for it otherwise.
	WantAddress bool `json:"want_address,omitempty"`
}

// RouterMapping is one port a router forwards from its internet side to a device, as typed numbers. Protocol is "tcp" or "udp".
type RouterMapping struct {
	ExternalPort int        `json:"external_port"`
	InternalPort int        `json:"internal_port"`
	Protocol     string     `json:"protocol"`
	Client       netip.Addr `json:"client"`
	Enabled      bool       `json:"enabled,omitempty"`
}

// RouterResult is what a router sensor learned, as flags, numbers and ids: nothing the router said. Problem is the id of why the router could
// not be read at all, and MappingsProblem why its list of forwarded ports could not be (the rest then still stands); the core owns the words
// for each id and treats an id it does not know as an unspecified failure. An address is never carried when the router did not state one.
type RouterResult struct {
	Answered        bool            `json:"answered,omitempty"`
	Gateway         bool            `json:"gateway,omitempty"`
	HasService      bool            `json:"has_service,omitempty"`
	Problem         string          `json:"problem,omitempty"`
	Mappings        []RouterMapping `json:"mappings,omitempty"`
	MappingsProblem string          `json:"mappings_problem,omitempty"`
	// ExternalAddr is the address of the router's internet side, valid only when WantAddress was set and the router stated one.
	ExternalAddr netip.Addr `json:"external_addr,omitempty"`
}

// RouterLooker is implemented by a stack with a router sensor module (Manifest.Looks). Like Looker it sends, through the host's ScopedGuard only.
// A failure is an *Error.
type RouterLooker interface {
	LookRouter(ctx context.Context, req RouterRequest) (RouterResult, error)
}

// Request is one HTTP request to a stack route, as plain data. The core has already signed the caller in and checked the route's access.
type Request struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	// Query is the raw query string, without the "?".
	Query string `json:"query,omitempty"`
	// Params are the values of the route's {name} wildcards.
	Params      map[string]string `json:"params,omitempty"`
	ContentType string            `json:"content_type,omitempty"`
	Body        []byte            `json:"body,omitempty"`
	// Grant is set only on a route whose RouteSpec names an action, after the core has checked step-up and decoded the body as the
	// action's parameters. It is the one-use permission the stack passes back through Host.Privileged.
	Grant string `json:"grant,omitempty"`
}

// Response is a stack's answer to a Request.
type Response struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
}

// Config gives a stack its settings document as JSON. The stack re-reads it when the core calls Stack.ConfigChanged and never reaches
// into the core's global settings.
type Config interface {
	// Load returns the stack's settings document (the SettingsSchema key).
	Load(ctx context.Context) (json.RawMessage, error)
	// Save merges the document over the stored one: a field it names replaces the stored field, a field it leaves out is kept, and a
	// document that does not fit the settings saves nothing (an *Error with CodeInvalid).
	Save(ctx context.Context, doc json.RawMessage) error
}

// Event is a typed message a stack publishes. The core decides where it goes.
type Event struct {
	Type    string          `json:"type"`
	Subject string          `json:"subject,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	At      time.Time       `json:"at"`
}

// Events publishes a stack's events. The stack never uses the core's event bus directly.
type Events interface {
	Publish(ctx context.Context, e Event) error
}

// Level is a log level.
type Level string

// Log levels.
const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// Logger writes one structured line. Fields are alternating key, value strings.
type Logger interface {
	Log(level Level, msg string, fields ...string)
}

// DataDir is a stack's storage: the files its manifest lists in Storage, and no others. A name outside that list is refused with
// CodeDenied, so what a stack may write is data the core checks, not a convention (D10). The core writes atomically, with the
// permissions it gives its own user content.
type DataDir interface {
	// Read returns the file's bytes; a file that does not exist yet fails with CodeNotFound.
	Read(name string) ([]byte, error)
	// Write replaces the file atomically.
	Write(name string, data []byte) error
	// Quarantine sets a file that could not be understood aside (as name + ".corrupt") so the stack can start again from an empty one.
	Quarantine(name string) error
}

// FilePather is implemented by a DataDir that can name where a file is, for a stack that keeps a database (SQLite opens a path, not bytes). Only a
// name the manifest lists in Storage resolves; any other is refused with CodeDenied, as for Read and Write.
type FilePather interface {
	Path(name string) (string, error)
}

// Boundary classifies a destination the way Constitution I.3 does.
type Boundary string

// The boundary of a destination.
const (
	BoundaryLAN      Boundary = "lan"
	BoundaryInternet Boundary = "internet"
	BoundaryBlocked  Boundary = "blocked" // always refused (loopback, link-local metadata and the like)
)

// Guard is the only way a stack opens an outbound connection (Constitution I.1 to I.3). DialContext applies DNS-rebinding protection
// and the LAN-versus-internet boundary at the socket; a stack that dials any other way fails the source scan in internal/archtest.
// It is a capability, not a data call: it returns a live connection.
type Guard interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
	Boundary(addr netip.Addr) Boundary
}

// FetchRequest asks the core for one guarded HTTPS GET. It is plain data and has no field for a method, a free header, a client or a
// redirect rule: the core sends a GET with the Accept value, follows only the redirects the guard allows, and checks the internet
// boundary, the status and the size before the body comes back. IfNoneMatch and IfModifiedSince hand back the marks of an earlier
// answer (FetchResponse.ETag, LastModified), so a server can say that nothing changed instead of sending the same file again.
type FetchRequest struct {
	URL    string `json:"url"`
	Accept string `json:"accept,omitempty"`
	// MaxBytes caps the body read; the core applies its own ceiling when this is larger or zero.
	MaxBytes        int    `json:"max_bytes,omitempty"`
	IfNoneMatch     string `json:"if_none_match,omitempty"`
	IfModifiedSince string `json:"if_modified_since,omitempty"`
}

// FetchResponse is what a successful (HTTP 200) fetch returned, or NotModified with no body when the request carried a mark and the
// server said the file is still the same; any other status is an *Error.
type FetchResponse struct {
	Body         []byte `json:"body,omitempty"`
	Truncated    bool   `json:"truncated,omitempty"`
	NotModified  bool   `json:"not_modified,omitempty"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
}

// Fetch makes one guarded GET (Constitution I.1 to I.3) so a stack does not re-implement the boundary, redirect, size and status checks.
// Failures are an *Error: CodeUnavailable when network or internet access is switched off (the stack can say so and stop), CodeDenied
// when a guard refused the address, a blocked domain or a redirect, CodeTimeout when it ran out of time, CodeInvalid for a URL the core
// will not send, and CodeInternal for any other failure, including an answer that was not HTTP 200.
type Fetch interface {
	Get(ctx context.Context, req FetchRequest) (FetchResponse, error)
}

// Gateway tells a stack the address of this network's default gateway, which only the core reads (the neighbour table). It is plain data.
// Default fails with CodeNotFound when the gateway is not known yet.
type Gateway interface {
	Default(ctx context.Context) (string, error)
}

// RunRequest asks the core to run a known program under the isolation library. It is plain data and has no field that relaxes the
// sandbox: no environment, no Unix-socket switch, no way to turn the jail off (ADR-0033). The core builds the clean environment.
type RunRequest struct {
	// Program names a program the core knows how to run (the core holds the table; a stack cannot name an arbitrary binary).
	Program string `json:"program"`
	// Args are the code-built arguments.
	Args []string `json:"args"`
	// Root is the directory the program runs in and may write to.
	Root string `json:"root"`
	// ReadPaths are extra directories it may read.
	ReadPaths []string `json:"read_paths,omitempty"`
	// NoNetwork denies the program new TCP connections where the kernel can.
	NoNetwork bool `json:"no_network,omitempty"`
	// TimeoutSeconds kills the program when exceeded.
	TimeoutSeconds int `json:"timeout_seconds"`
	// MaxOutputBytes caps the stdout kept.
	MaxOutputBytes int `json:"max_output_bytes"`
}

// RunResult is what a run produced.
type RunResult struct {
	Stdout    []byte `json:"stdout"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Isolation runs known programs under the sandbox. Failures are an *Error: CodeUnavailable when the host cannot confine the program,
// CodeTimeout when it ran out of time (the partial stdout is still returned), CodeNotFound when the program is not installed.
type Isolation interface {
	Run(ctx context.Context, req RunRequest) (RunResult, error)
}

// PrivilegedRequest asks the core to run one catalogue action in the privileged helper. The core checks that the grant is one it minted,
// unused and unexpired, and that it was minted for exactly this action and these parameters, before it calls the helper; a stack cannot
// mint a grant or change the parameters it was given.
type PrivilegedRequest struct {
	Grant  string          `json:"grant"`
	Action string          `json:"action"`
	Params json.RawMessage `json:"params"`
}

// PrivilegedResult is what the helper returned: raw bounded bytes the stack must parse itself (the helper never does).
type PrivilegedResult struct {
	Kind      string `json:"kind"`
	Data      []byte `json:"data"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Privileged runs a granted action in the privileged helper. Failures are an *Error: CodeDenied when the grant is not valid for this
// request or the helper refused it, CodeUnavailable when the helper is not installed or the host cannot confine the service's children,
// CodeInvalid for parameters the catalogue refuses, CodeTimeout when it ran out of time.
type Privileged interface {
	Run(ctx context.Context, req PrivilegedRequest) (PrivilegedResult, error)
}

// MaxNotifyBytes bounds the text of one message that crosses the notify port.
const MaxNotifyBytes = 16 * 1024

// Notify is the one way a stack sends the owner a message it did not word through the core's alert table: the owner's own text, stored by
// the stack and sent back unchanged (a reminder), or a sentence the stack words from fixed words around the owner's own label and numbers it
// formatted itself (a value watch, ADR-0110), never text a service or a device supplied. A channel is a connector type such as "telegram", never an address or a token; the core
// sends only to a connector the owner enabled, as plain text that is never parsed as markup. Failures are an *Error: CodeInvalid for a
// channel that is not enabled or a text that is empty or longer than MaxNotifyBytes, CodeUnavailable when nothing could be reached.
type Notify interface {
	// Channels lists the connector types that are enabled now.
	Channels(ctx context.Context) ([]string, error)
	// Send sends text to one enabled connector type.
	Send(ctx context.Context, channel, text string) error
}

// NoticeItem is one thing found: plain data the core words. Title and Link are what the source gave; the core clips the title to one line and sends only
// an http or https link.
type NoticeItem struct {
	Title string `json:"title"`
	Link  string `json:"link,omitempty"`
}

// NoticeChange is one changed fact: the 1-based index of the item it is about, and a short was and now.
type NoticeChange struct {
	Item int    `json:"item"`
	Was  string `json:"was"`
	Now  string `json:"now"`
}

// NoticeRequest is what a stack offers: the watch's name, the items and the changed facts. It has no prose of the stack's own: the core words the
// message from fixed wording around these fields.
type NoticeRequest struct {
	Watch   string         `json:"watch"`
	Items   []NoticeItem   `json:"items"`
	Changes []NoticeChange `json:"changes,omitempty"`
}

// MaxNoticeItems bounds the items of one notice; a request over it is refused with CodeInvalid, never cut.
const MaxNoticeItems = 50

// Notice is the one way a stack has the core tell the owner something it found. The core words and sends the message; a channel is a connector type
// such as "telegram", never an address, and one that is not enabled is refused. Failures are an *Error: CodeInvalid for a channel that is not enabled,
// an empty request or one over MaxNoticeItems, CodeUnavailable when the connector could not be reached. Nothing was sent when it fails.
type Notice interface {
	Send(ctx context.Context, channel string, n NoticeRequest) error
	// Brief sends the short summary of a written brief (ADR-0083). The same rules hold: the core words it, a channel is a connector type, and nothing is sent
	// when it fails.
	Brief(ctx context.Context, channel string, n BriefNoticeRequest) error
}

// MaxBriefNoticeStories bounds the stories of a brief summary; a request over it is refused with CodeInvalid, never cut.
const MaxBriefNoticeStories = 10

// BriefNoticeHome is one home fact of a brief summary by its id and count only. The core words it again from its own table and drops an id it has no words
// for, so the sentence a stack stored is never sent on (ADR-0036, ADR-0077).
type BriefNoticeHome struct {
	ID    string `json:"id"`
	Count int    `json:"count,omitempty"`
}

// BriefNoticeRequest is what the Brief offers to tell the owner: the brief's name, its top stories (a headline and a link, as the source gave them) and the home
// facts by id. It has no prose and no link to the brief itself: the core words the message and adds the address of the brief only when it knows one.
type BriefNoticeRequest struct {
	Name    string            `json:"name"`
	Stories []NoticeItem      `json:"stories"`
	Home    []BriefNoticeHome `json:"home,omitempty"`
	// Weather is the first coming hour of the brief's forecast, as typed values only (ADR-0083, amended by ADR-0116). A zero Condition means no line; the
	// place is never part of it.
	Weather BriefNoticeWeather `json:"weather"`
}

// BriefNoticeWeather is the one weather fact a brief summary may carry: a condition word of the core's table, a whole-degree temperature and a rain chance. A
// value the service did not give has its Has flag false and the number beside it must not be shown. The core words the line again from its own table and drops
// a condition it has no words for, so nothing the weather service wrote reaches a phone, and the place's name and coordinates are not in this type at all.
type BriefNoticeWeather struct {
	Condition      string  `json:"condition,omitempty"`
	HasTemperature bool    `json:"has_temperature,omitempty"`
	Temperature    float64 `json:"temperature,omitempty"`
	HasRainChance  bool    `json:"has_rain_chance,omitempty"`
	RainChance     float64 `json:"rain_chance,omitempty"`
}

// MaxHomeLines bounds one answer of the Home port; the core sends no more and a stack takes no more.
const MaxHomeLines = 16

// HomeLine is one fact about the home network or radio (ADR-0077): ID names the fact in the core's own table, Count is a number the core clamped, and Words
// is the sentence the core wrote for that ID. It is typed on purpose: the core builds Words from fixed text, never from anything a device, a frame or a
// resolver sent, so no address, name, tag or network name can be in it. A stack shows it to the owner as text and does nothing else with it: it is
// not a model prompt and not a fetch target. It reaches a connector only as ID and Count (BriefNoticeHome, ADR-0083), which the core words again from its own
// table: the Words a stack stored are never sent on.
type HomeLine struct {
	ID    string `json:"id"`
	Count int    `json:"count,omitempty"`
	Words string `json:"words"`
	// Level ranks the fact (ADR-0084): one of the HomeLevel words, set by the core from its own table by ID and never from anything a device or a stack sent. A
	// stack stores it and shows it; a line without one (an edition written before levels) is read as routine.
	Level string `json:"level,omitempty"`
}

// The levels of a HomeLine: Critical is serious on its own and is shown loudly and sent to a phone first; Check is worth a look; Info is routine.
const (
	HomeLevelCritical = "critical"
	HomeLevelCheck    = "check"
	HomeLevelInfo     = "info"
)

// Home is the one way a stack reads what the core knows of the home. It is pulled (the core never pushes), read-only and bounded by MaxHomeLines. A
// failure is an *Error: CodeUnavailable when the core cannot say.
type Home interface {
	Lines(ctx context.Context) ([]HomeLine, error)
}

// MaxDayItems bounds one answer of the Day port; the core sends no more and a stack takes no more.
const MaxDayItems = 16

// DayItem is one of the owner's own reminders for the day asked about: the time it falls due, as "15:04" in the owner's zone, and the owner's own words for
// it, clipped to one line by the core. Repeats is true for a reminder that comes round again. It carries nothing else of the reminder (no id, channel,
// status or zone).
type DayItem struct {
	Clock   string `json:"clock"`
	Title   string `json:"title"`
	Repeats bool   `json:"repeats,omitempty"`
}

// Day is the one way a stack reads the owner's reminders for a day (ADR-0083). It is pulled (the core never pushes), read-only and bounded by MaxDayItems:
// today, or tomorrow when asked, in the owner's zone, paused and finished reminders left out, earliest first. The titles are the owner's own words: a stack
// shows them to the owner as text and does nothing else with them (not a model prompt, not a fetch target, not a message to a connector). A failure is an
// *Error: CodeUnavailable when Reminders is off or cannot be read, which a stack must show as such and never as an empty day.
type Day interface {
	Items(ctx context.Context, tomorrow bool) ([]DayItem, error)
}

// MaxFollowUpRef bounds the id of a follow-up timer: the core's own short token, never text a model wrote.
const MaxFollowUpRef = 40

// FollowUp is the one way a stack makes the core run a follow-up (ADR-0117). Fire names the timer by the id the core gave it and carries nothing else:
// the core looks the id up, checks it is still open and runs the task it holds, no wider than the chat that made it. A nil answer means the timer is
// settled (run, queued, missed or cancelled: the stack drops it); an *Error with CodeUnavailable means the core could not take it now and the stack
// asks again later; CodeNotFound means the core has no such follow-up and the stack drops the timer.
type FollowUp interface {
	Fire(ctx context.Context, ref string) error
}

// The two volumes the Machine port reports, by the core's own names: the system disk and the service account's home (the same two the network audit
// checks). A raw mount point is never given, because it can hold an account name or a label the owner typed. Home is left out when it is on the same
// volume as the system disk.
const (
	MachineDiskSystem = "system"
	MachineDiskHome   = "home"
	MaxMachineDisks   = 2
)

// MachineDisk is how full one fixed volume is. Name is MachineDiskSystem or MachineDiskHome. UsedPercent is the part of the volume in use, counting what an
// ordinary account may not use as used, 0 to 100; FreeGB is what an ordinary account may use, in binary gigabytes.
type MachineDisk struct {
	Name        string  `json:"name"`
	UsedPercent float64 `json:"used_percent"`
	FreeGB      float64 `json:"free_gb"`
	TotalGB     float64 `json:"total_gb"`
}

// MachineView is this computer's resource use at the moment of asking. A reading that could not be taken has its Has flag false and the number beside it
// zero, and it must never be shown or compared as 0 (port types are plain data, so unknown is a flag and not a missing pointer). CPUPercent is the average
// busy part of all cores since the core last asked, not an instant; MemoryPercent is (total - available) / total. Swap is not part of it.
type MachineView struct {
	HasCPU        bool          `json:"has_cpu,omitempty"`
	CPUPercent    float64       `json:"cpu_percent,omitempty"`
	HasMemory     bool          `json:"has_memory,omitempty"`
	MemoryPercent float64       `json:"memory_percent,omitempty"`
	Disks         []MachineDisk `json:"disks,omitempty"`
}

// The keys of the answer an agent reads for the machine, in a chat's tool, a panel's read and a watch's path: {"cpu_percent":..,"memory_percent":..,
// "disks":{"system":{"used_percent":..,"free_gb":..,"total_gb":..},"home":{..}}}. A value that is not known is left out. A test on each side holds its
// answer to these lists.
var (
	MachineAnswerKeys     = []string{"cpu_percent", "memory_percent", "disks"}
	MachineAnswerDiskKeys = []string{"used_percent", "free_gb", "total_gb"}
)

// Machine is the one way a stack reads this computer's resource use. It is pulled (the core never pushes), read-only, reads the core's cached host reading
// (never the process table) and is bounded by MaxMachineDisks. A failure is an *Error with CodeUnavailable and a fixed sentence.
type Machine interface {
	Now(ctx context.Context) (MachineView, error)
}

// The bounds of the Script port. The core's runner holds the same numbers (platform/scriptrun, core/scriptsource); a test on each side pins them.
const (
	MaxScriptCodeBytes   = 16 << 10
	MaxScriptInputBytes  = 4 << 20
	MaxScriptOutputBytes = 64 << 10
)

// ScriptRequest is everything a stack may say about one run: the script, the recorded shape of the data it was written for (the JSON of the core's
// shape description, which the core checks the input against before it runs anything) and the input. There is no program name, argument, limit or
// switch: the core decides how a script runs.
type ScriptRequest struct {
	Code  string          `json:"code"`
	Paths json.RawMessage `json:"paths"`
	Input json.RawMessage `json:"input"`
}

// ScriptResult is the JSON the script printed, compacted and at most MaxScriptOutputBytes. It is the script's own words about the owner's data: show
// it as text in a typed piece, never to a model as instructions and never as markup.
type ScriptResult struct {
	Output json.RawMessage `json:"output"`
}

// Script is the one way a stack runs a model-written transform. A failure is an *Error with a fixed sentence and never the script's own text:
// CodeInvalid for input that is not JSON, data whose shape changed since the script was written, or output that is not JSON or that the script failed
// to produce; CodeDenied when the jail refused something the script tried; CodeTimeout when it ran past its limits; CodeUnavailable when this host cannot
// confine a script or too many are running (try again later).
type Script interface {
	Run(ctx context.Context, req ScriptRequest) (ScriptResult, error)
	// StartBuild starts building a script for a request over a source's answer and returns the build's id at once; the build takes minutes and runs in the
	// core. The core tells the builder model the request and the answer's shape and never a value of the answer. CodeInvalid for a request or answer that
	// cannot be built from, CodeUnavailable while another build runs.
	StartBuild(ctx context.Context, req ScriptBuildRequest) (string, error)
	// Build reads a build by id: building, ready or failed, with fixed sentences for a failure. CodeNotFound for an id that is unknown or forgotten.
	Build(ctx context.Context, id string) (ScriptBuild, error)
	// CancelBuild stops a running build. CodeNotFound for an unknown id.
	CancelBuild(ctx context.Context, id string) error
	// TakeBuild hands over a ready build's request, script and recorded shape once and forgets the build: what a save stores. CodeNotFound when the build is
	// unknown, not ready or already taken.
	TakeBuild(ctx context.Context, id string) (ScriptDraft, error)
}

// MaxScriptRequestRunes is the longest request a build takes.
const MaxScriptRequestRunes = 600

// What a build writes (ScriptBuildRequest.Kind): a script over a source's answer, or a widget for a dashboard card (ADR-0159), which is written from the
// request alone and runs only in the core's widget frame in the owner's browser. The core never runs it.
const (
	BuildScript = ""
	BuildWidget = "widget"
)

// MaxWidgetCodeBytes bounds a widget: its markup, style and script together.
const MaxWidgetCodeBytes = 48 << 10

// ScriptBuildRequest is what a stack may ask of a build: what the owner wants, in their words, and the source's answer to shape it on.
type ScriptBuildRequest struct {
	// Kind is BuildScript or BuildWidget. A widget takes only Request, Previous and Readings; Input, Hint and Fields with it are CodeInvalid.
	Kind string `json:"kind,omitempty"`
	// Previous is the code of the widget or script the request changes, empty for a new one.
	Previous string          `json:"previous,omitempty"`
	Request  string          `json:"request"`
	Input    json.RawMessage `json:"input"`
	// Hint is a note about the answer: what the owner wrote about the read it comes from (its description and where it picks values), or, for a script
	// over MCP calls, where each value the request needs is in the joined answers. The core cleans and caps it.
	Hint string `json:"hint,omitempty"`
	// Fields are the values a script over MCP calls is built to read, with every place each is read in Input (added 2026-12-21 with the owner's yes).
	// The core checks a passing dry run against them: an answer that stays the same when a field's value changes, while it repeats another value of
	// the same call's answer, gets the build's one re-ask. They name places, never values. At most MaxScriptFields, each with at most
	// MaxScriptFieldPlaces places; more is CodeInvalid.
	Fields []ScriptField `json:"fields,omitempty"`
	// Readings are the values a widget will be given (ADR-0160, added 2026-12-22 with the owner's yes): what each is called and its shape, so the builder
	// can draw it, never a value. At most MaxWidgetReadings; more, or any with a script, is CodeInvalid.
	Readings []WidgetReading `json:"readings,omitempty"`
}

// WidgetReading is one value a widget is given, as its builder is told of it: a panel piece's title and kind, its unit, and a table's headings.
type WidgetReading struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Unit    string   `json:"unit,omitempty"`
	Columns []string `json:"columns,omitempty"`
}

// MaxWidgetReadings bounds ScriptBuildRequest.Readings: as many as a panel has pieces.
const MaxWidgetReadings = 8

// ScriptField is one value a script is built to read: the label the model gave it and the RFC 6901 JSON Pointers of every place it is read in the
// build's input (several for a path that fans out over a list).
type ScriptField struct {
	Label string   `json:"label"`
	At    []string `json:"at"`
}

// Bounds on ScriptBuildRequest.Fields: four calls of eight fields, and the places one field's path may reach in a list.
const (
	MaxScriptFields      = 32
	MaxScriptFieldPlaces = 64
)

// ScriptBuild is a build as the owner may see it. Code and Result are the builder's own words about the owner's data: show them as text only.
type ScriptBuild struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind,omitempty"`
	State          string   `json:"state"` // "waiting" (queued for the model), "building", "ready" or "failed"
	Failure        string   `json:"failure,omitempty"`
	Sentence       string   `json:"sentence,omitempty"`
	Reason         string   `json:"reason,omitempty"` // the builder's one-line "cannot", as text only
	Fields         []string `json:"fields,omitempty"` // the places the data holds a value: keys, never values
	Detail         string   `json:"detail,omitempty"` // what happened to a script that crashed: an error name and the model's own line, as text only
	Request        string   `json:"request"`
	Stage          string   `json:"stage,omitempty"`        // what a running build is doing: waiting, asking, loading, thinking, writing, testing or fixing
	Chars          int      `json:"chars,omitempty"`        // characters the model has written in that stage (a count, never text)
	IdleSeconds    int      `json:"idle_seconds,omitempty"` // seconds since the build last changed stage or the model last wrote
	Try            int      `json:"try,omitempty"`          // 1, or 2 once the first script crashed on the real data
	ElapsedSeconds int      `json:"elapsed_seconds"`
	// ExpiresInSeconds is how long the core still keeps a finished build at the most; newer builds can push it out sooner.
	ExpiresInSeconds int             `json:"expires_in_seconds,omitempty"`
	Code             string          `json:"code,omitempty"`
	Result           json.RawMessage `json:"result,omitempty"`
}

// ScriptDraft is a ready build taken for saving: the three things a saved script holds. A widget has no Paths.
type ScriptDraft struct {
	Kind    string          `json:"kind,omitempty"`
	Request string          `json:"request"`
	Code    string          `json:"code"`
	Paths   json.RawMessage `json:"paths"`
}

// MaxWeatherHours bounds one answer of the Weather port; the core sends no more and a stack takes no more.
const MaxWeatherHours = 12

// WeatherNotSetUp is the message of the CodeUnavailable error the Weather port gives while the owner has chosen no place or service (or a service that
// needs a key has none yet). A stack shows "not set up" with a way to fix it for this one, and "unavailable" for any other CodeUnavailable.
const WeatherNotSetUp = "weather is not set up"

// WeatherHour is the weather for one hour. Time is RFC 3339 in UTC; Condition is one of the core's words (clear, partly_cloudy, cloudy, fog, drizzle,
// rain, showers, snow, thunderstorm, unknown). A value the service did not give is not known: its Has flag is false and the number beside it is zero and
// must not be shown (port types are plain data, so unknown is a flag and not a missing pointer).
type WeatherHour struct {
	Time           string  `json:"time"`
	Condition      string  `json:"condition"`
	HasTemperature bool    `json:"has_temperature,omitempty"`
	Temperature    float64 `json:"temperature,omitempty"`
	HasFeelsLike   bool    `json:"has_feels_like,omitempty"`
	FeelsLike      float64 `json:"feels_like,omitempty"`
	HasRainChance  bool    `json:"has_rain_chance,omitempty"`
	RainChance     float64 `json:"rain_chance,omitempty"`
	HasWind        bool    `json:"has_wind,omitempty"`
	WindKmh        float64 `json:"wind_kmh,omitempty"`
	// Night is true when the service says the hour is dark; false (also when the service said nothing) draws the day art. It is not sent to a connector.
	Night bool `json:"night,omitempty"`
}

// MaxWeatherDays bounds the days one answer carries, the same bound the core's own reading keeps.
const MaxWeatherDays = 5

// WeatherDay is the weather for one day: Date is YYYY-MM-DD in the place's own time, Condition one of the core's words, and a high, low or chance of
// rain the service did not give is not known (its Has flag is false and the number beside it must not be shown).
type WeatherDay struct {
	Date          string  `json:"date"`
	Condition     string  `json:"condition"`
	HasHigh       bool    `json:"has_high,omitempty"`
	High          float64 `json:"high,omitempty"`
	HasLow        bool    `json:"has_low,omitempty"`
	Low           float64 `json:"low,omitempty"`
	HasRainChance bool    `json:"has_rain_chance,omitempty"`
	RainChance    float64 `json:"rain_chance,omitempty"`
	// Sunrise and Sunset are RFC 3339 in UTC; empty when not known.
	Sunrise string `json:"sunrise,omitempty"`
	Sunset  string `json:"sunset,omitempty"`
}

// The keys of one hour and one day in the weather an agent reads: the assistant's weather tool and a dashboard panel's weather read both answer
// {"hours":[...],"days":[...]} with these keys (a value that is not known is left out), so a path the model tried in chat reads the same value in a panel
// (ADR-0118). A test on each side holds its answer to these lists.
var (
	WeatherAnswerHourKeys = []string{"time", "condition", "temperature", "feels_like", "rain_chance", "wind_kmh"}
	WeatherAnswerDayKeys  = []string{"date", "condition", "high", "low", "rain_chance", "sunrise", "sunset"}
)

// WeatherView is the answer of the Weather port: the place's name as the owner picked it, the next hours (temperatures in °C), the coming days, the
// service's attribution, and, when a refresh failed and this is the last good forecast, Stale with its age in minutes.
type WeatherView struct {
	Place       string        `json:"place"`
	Hours       []WeatherHour `json:"hours"`
	Days        []WeatherDay  `json:"days,omitempty"`
	Attribution string        `json:"attribution"`
	Stale       bool          `json:"stale,omitempty"`
	AgeMinutes  int           `json:"age_minutes,omitempty"`
}

// Weather is the one way a stack reads the weather (ADR-0092). It is pulled (the core never pushes), read-only and bounded by MaxWeatherHours: the next
// hours from the moment of asking. A failure is an *Error: CodeUnavailable, with the message WeatherNotSetUp while nothing is set up, and any other text
// for a service that cannot be reached, which a stack must show as such and never as fine weather.
type Weather interface {
	NextHours(ctx context.Context, n int) (WeatherView, error)
}

// The bounds of one model call (ADR-0071): a call over either is refused with CodeInvalid, never truncated.
const (
	MaxModelPromptBytes = 64 * 1024
	MaxModelAnswerBytes = 16 * 1024
)

// ModelRequest is one question: a system text and a user text. Nothing else crosses: no model name, no tools, no history.
type ModelRequest struct {
	System string `json:"system"`
	User   string `json:"user"`
	// JSON says the answer must be one JSON object, which the stack parses. A model on this computer is then held to JSON by its server and answers
	// in seconds, not minutes; any other model is left to follow the instruction in the prompt. The stack still checks what it gets.
	JSON bool `json:"json,omitempty"`
	// OwnerWaits says the owner asked for this answer and is waiting to see it ("check now"). Any other call is background work, which the core may hold
	// for some minutes while the owner is using a model on this computer.
	OwnerWaits bool `json:"owner_waits,omitempty"`
}

// ModelResponse is the model's answer as text.
type ModelResponse struct {
	Text string `json:"text"`
}

// Model asks the core's configured model one question (ADR-0071). The core picks the model, local or cloud, as the owner set it up, and sends no tool
// list, memory or history with it. Failures are an *Error: CodeInvalid for an empty or oversized prompt or an answer over MaxModelAnswerBytes, CodeDenied
// when the stack's daily limit is spent, CodeUnavailable when the module is off, a call is already running or no model could answer, CodeTimeout when it
// ran out of time.
type Model interface {
	Complete(ctx context.Context, req ModelRequest) (ModelResponse, error)
}

// Schedule evaluates cron expressions (five fields: minute, hour, day of month, month, day of week; or a descriptor such as @daily; never seconds).
// Next is the first time strictly after the given time at which the expression fires, in the given time's own location, and the zero time when it
// never fires again. An expression that is not valid is an *Error with CodeInvalid and the grammar's own message.
type Schedule interface {
	Next(expr string, after time.Time) (time.Time, error)
}

// HTTPOptions are what a stack may ask of the client it is given: nothing that widens the guard, only the extra trust a server it was told to use
// needs. Plain data.
type HTTPOptions struct {
	// RootCAPEM is one or more PEM certificates to trust in addition to the system's, for a server with its own certificate authority.
	RootCAPEM []byte `json:"root_ca_pem,omitempty"`
	// PinSHA256 is the SHA-256 of the one certificate the server must present (32 bytes). The client then accepts that certificate and no other,
	// whatever its names or who signed it: for a service on the owner's network that made its own certificate for a name that is not the address it
	// is reached at. A different certificate fails the handshake with a *tls.CertificateVerificationError that carries the one presented.
	PinSHA256 []byte `json:"pin_sha256,omitempty"`
}

// HTTP hands a stack an *http.Client whose every connection is dialled through the core's guard (Constitution I.1 to I.3): DNS-rebinding protection
// and the LAN-versus-internet boundary apply at the socket, the environment's proxy is never used, a redirect is followed only to the same host,
// and there is no overall timeout (a streamed answer must not be cut), so the caller bounds each call with a context. Like Guard it is a
// capability, not a data call. Failures are an *Error: CodeInvalid for an option that does not parse.
type HTTP interface {
	Client(opts HTTPOptions) (*http.Client, error)
}

// The bounds on what a stack that provides dynamic tools may offer. The core enforces them and cuts or drops what exceeds them.
const (
	// MaxDynamicToolName is the longest name a tool the model sees may have.
	MaxDynamicToolName = 64
	// MaxDynamicToolDescription is the longest description kept, in bytes.
	MaxDynamicToolDescription = 1024
	// MaxDynamicToolSchema is the largest JSON schema kept, in bytes.
	MaxDynamicToolSchema = 16 * 1024
	// MaxDynamicTools is the most tools one stack may offer in all.
	MaxDynamicTools = 128
	// MaxDynamicResult is the largest answer of one call that crosses back, in bytes.
	MaxDynamicResult = 256 * 1024
)

type resultCharsKey struct{}

// WithResultChars tells a dynamic tool how many characters of its answer the chat keeps, so the tool can fit its answer itself (whole items
// and a note saying what was left out) instead of the core cutting it in the middle. It is advice that rides on the call, like a deadline:
// the tool still bounds its answer by MaxDynamicResult. Zero or less sets nothing.
func WithResultChars(ctx context.Context, chars int) context.Context {
	if chars <= 0 {
		return ctx
	}
	return context.WithValue(ctx, resultCharsKey{}, chars)
}

// ResultChars is the number WithResultChars set on ctx, or zero when none was set (the tool keeps its own bound).
func ResultChars(ctx context.Context) int {
	n, _ := ctx.Value(resultCharsKey{}).(int)
	return n
}

// ValidDynamicToolName reports whether name is one the model's tool-calling interface accepts: letters, digits, underscore and hyphen, from
// one to MaxDynamicToolName characters.
func ValidDynamicToolName(name string) bool {
	if name == "" || len(name) > MaxDynamicToolName {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// When the owner asks for a panel the core calls propose_panel itself, with their own words in place of a draft (ADR-0177): once before the model, where only
// words that leave nothing open make a card or a question, and once after it, where the model made none. The arguments are in no schema, so no model is told of them.
const (
	// OwnerRequestArg holds what the owner asked for, and OwnerAnswersArg what they answered to the questions since, oldest first.
	OwnerRequestArg = "owner_request"
	OwnerAnswersArg = "owner_answers"
	// OwnerFirstArg says that the model has not tried yet.
	OwnerFirstArg = "owner_first"
	// OwnerChangeArg is a later message that asks for less of the panel these words made: "show only the temperature".
	OwnerChangeArg = "owner_change"
	// OwnerSeenArg is the calls ([]SeenCall) that told the model something in this run, latest last: one of them may be what the owner asked for.
	OwnerSeenArg = "owner_seen"
	// DraftReplyCard is the kind of a card that is no card: its data is a DraftReply, which the core gives the owner as the chat's own answer.
	DraftReplyCard = "draft_reply"
	// DraftScriptCard is the kind of the card of a started script build. propose_panel sends one too, where the owner's words ask for a value to be worked out.
	DraftScriptCard = "script_draft"
)

// SeenCall is one call of a tool, as the model made it.
type SeenCall struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args,omitempty"`
}

// DraftReply is what the owner is told or asked instead of a draft. Choices are for buttons, none for a question answered in the owner's own words.
type DraftReply struct {
	Text    string   `json:"text"`
	Choices []string `json:"choices,omitempty"`
}

// The Agents stack's draft tools, named here because the core offers next steps that use them (ADR-0100): propose_panel drafts a dashboard
// panel, propose_source drafts an HTTP source, propose_watch drafts a value watch and propose_board drafts a dashboard board of several panels. None saves anything.
const (
	ProposePanelTool  = "propose_panel"
	ProposeSourceTool = "propose_source"
	ProposeWatchTool  = "propose_watch"
	ProposeBoardTool  = "propose_board"
	// ProposeScriptTool starts the build of a script over one source's answer (ADR-0152); it takes the owner's words and never code.
	ProposeScriptTool = "propose_script_source"
	// ProposeMCPReadTool drafts a saved read of an MCP server set to Allow: one tool with its arguments fixed, which the owner saves with a step-up
	// (ADR-0154 amended), so a script can be built over it. It saves nothing.
	ProposeMCPReadTool = "propose_mcp_read"
	// ProposeWidgetTool starts the build of a widget for a dashboard card (ADR-0159); it takes the owner's words and never code.
	ProposeWidgetTool = "propose_widget"
)

// DraftFixRule is the one rule for when the model drafts a fix with a draft tool (ADR-0106): when what the owner saved cannot answer, it drafts in the
// same reply instead of asking first, because a draft is only a card the owner reviews and saves. Every note and tool description that sends the
// model to a draft tool ends with it, so the wording cannot drift apart.
const DraftFixRule = "Draft the fix in the same reply, without asking first: it is only a card the owner reviews and saves. " +
	"A question a saved read already answers gets its answer, not a draft."

// DynamicTool is one tool a stack offers at run time. Name is the name the model sees; the core refuses a name that is not valid, that a built-in
// or a declared tool has, or that appears twice. Description and Schema are text from outside and the core cuts and cleans them. Source is who
// provides it (an MCP server's name), shown on the approval prompt and in the step timeline; Title is the tool's own short name. Ask says the owner
// wants to approve each call: the guardrail engine refuses an unapproved call of such a tool.
type DynamicTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Source      string          `json:"source,omitempty"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"schema"`
	Ask         bool            `json:"ask,omitempty"`
	// ReadOnly says a call changes nothing: the stack's own reads, or an MCP tool its server marks so. It gives no permission. When such a call fails, the
	// other reads of the same step still run.
	ReadOnly bool `json:"read_only,omitempty"`
}

// ToolResult is the answer of one dynamic tool call as text for the model: what the tool returned, or its own error message when IsError is set
// (a tool that ran and failed, not a failure to reach it). Truncated says the text was cut at MaxDynamicResult.
type ToolResult struct {
	Text      string `json:"text"`
	IsError   bool   `json:"is_error,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	// Corrective is set with IsError when the refusal carries the answer the call was checked against (a draft's fields read nothing from what its tool
	// really answered): the model is shown that answer to correct the draft, so the core does not count it with a tool's failures.
	Corrective bool `json:"corrective,omitempty"`
	// Card is a card the tool asks the chat to show the owner beside the answer; the model never sees it. An empty Kind is no card.
	Card ToolCard `json:"card,omitzero"`
}

// ToolCard is a card for the owner: a kind the screen knows (it draws nothing for a kind it does not) and that kind's data, checked by the
// stack that made it. The core shows it only in a web chat someone is watching, never in an unattended run or a connector chat.
type ToolCard struct {
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data,omitempty"`
}

// CleanText makes a piece of text from outside fit for a prompt or a screen: bytes that are not UTF-8 become a question mark, control characters other
// than a new line, a carriage return and a tab are removed, and the result is cut at limit bytes on a character boundary. Both the stack and the core use
// it, so the two never clean text differently.
func CleanText(s string, limit int) string {
	s = strings.ToValidUTF8(s, "?")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || (r >= 0x20 && r != 0x7f && (r < 0x80 || r >= 0xa0)) {
			return r
		}
		return -1
	}, s)
	if len(s) <= limit {
		return s
	}
	end := limit
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// ToolSource is implemented by a stack whose manifest sets DynamicTools. The core calls it, so it is a method set and not a Host port. ListTools
// must answer at once from what the stack already knows, and answer with nothing while the stack is off, not running or cannot reach what it
// serves: no run may wait on it. CallDynamic runs one tool by the name ListTools gave, with JSON arguments; a failure to reach the tool is an
// *Error, a tool that ran and failed is a ToolResult with IsError.
type ToolSource interface {
	ListTools(ctx context.Context) ([]DynamicTool, error)
	CallDynamic(ctx context.Context, name string, args json.RawMessage) (ToolResult, error)
}

// ServiceSource is implemented by a stack that connects the owner's services (ADR-0099): the MCP servers and HTTP sources of the Agents stack.
// The core calls it to show each service on the assistant's capability panel. Like ListTools it answers at once from what the stack already
// holds and never waits on a service.
type ServiceSource interface {
	Services(ctx context.Context) ([]Service, error)
}

// The kinds and statuses of a service.
const (
	ServiceMCP  = "mcp"
	ServiceHTTP = "http"

	ServiceReady   = "ready"
	ServiceFailing = "failing"
	ServiceOff     = "off"
)

// Bounds on what a stack reports about its services; the core cuts anything beyond them.
const (
	MaxServices     = 48
	MaxServiceParts = 24
)

// Service is one service as the owner saved it: its kind and name (the owner's own), how it stands, in fixed words when it fails, whether a chat
// asks before each call (an MCP server set to Ask) and whether it publishes a guide; and its parts: the tools it offers (Name is the offered
// tool name, About the server's own name for it) or the reads saved for it (Name the read's name, About what it answers). Tool is the one
// tool an HTTP source is offered as; Panel says a panel may read the service (panels are on and a call would not ask). Host is the host name
// or address the service is reached at, with no scheme, port or path; the core keeps the terminal from naming it (ADR-0104).
type Service struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Host    string `json:"host,omitempty"`
	Status  string `json:"status"`
	Problem string `json:"problem,omitempty"`
	Ask     bool   `json:"ask,omitempty"`
	Guide   bool   `json:"guide,omitempty"`
	Panel   bool   `json:"panel,omitempty"`
	Tool    string `json:"tool,omitempty"`
	// IdleDays is how many days the service has gone unused, once that is a month or more and the owner has not chosen to keep it.
	IdleDays int           `json:"idle_days,omitempty"`
	Parts    []ServicePart `json:"parts,omitempty"`
	// ScriptReads are the reads a script may be built over now, decided by the stack that owns the settings: an HTTP source's reads, or an MCP
	// server's saved reads while it is on and set to Allow (ADR-0154). The menu offers a script line only for these, so it cannot offer one that
	// propose_script_source refuses. Name is the read's name, About what it answers, Fields the labels of the values it picks.
	ScriptReads []ServicePart `json:"script_reads,omitempty"`
}

// ServicePart is one tool or read of a service.
type ServicePart struct {
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
	// Cut is set on an HTTP source's read whose last chat call was too large for the chat (ADR-0106): a read that picks fewer values would fit.
	Cut bool `json:"cut,omitempty"`
	// Fields are the labels of the values a read picks (an HTTP source's read only): what it holds, which the next-step examples are chosen from.
	Fields []string `json:"fields,omitempty"`
}

// PortTypes are the request, result and event types that cross a port. A test checks that each is plain data and survives a JSON
// round trip (Constitution IV.6).
func PortTypes() []any {
	return []any{Manifest{}, Event{}, FetchRequest{}, FetchResponse{}, ModuleStatus{}, Tally{}, RunRequest{}, RunResult{}, Error{}, ToolSpec{}, RouteSpec{}, Request{}, Response{}, PrivilegedRequest{}, PrivilegedResult{}, StackFinding{}, LookRequest{}, LookResult{}, Pair{}, WebTarget{}, WebRequest{}, WebHit{}, WebResult{}, CertFact{}, CertResult{}, RouterRequest{}, RouterMapping{}, RouterResult{}, Observation{}, SecretHit{}, Alert{}, StorageUse{}, LANDevice{}, AirFact{}, AirReport{}, HTTPOptions{}, DynamicTool{}, ToolResult{}, ToolCard{}, Service{}, ServicePart{}, ModelRequest{}, ModelResponse{}, HomeLine{}, DayItem{}, WeatherHour{}, WeatherDay{}, WeatherView{}, MachineDisk{}, MachineView{}, BriefNoticeHome{}, BriefNoticeWeather{}, BriefNoticeRequest{}}
}
