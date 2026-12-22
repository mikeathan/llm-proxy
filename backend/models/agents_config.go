package models

// AgentsConfig is the host-wide policy of the Agents stack (settings.yml → agents:). Like NetauditConfig it is not part of
// UserSettings, so saving the ordinary settings form cannot overwrite it. The parts have always run, so each switch is a negative
// flag: an install with nothing stored keeps them on.
type AgentsConfig struct {
	// ActivityOff stops the agent security record: refused tool calls, approvals and new destinations are no longer kept or
	// alerted about.
	ActivityOff bool `yaml:"activity_off,omitempty" json:"activity_off"`
	// SecretsPassOff stops the nightly look through workspace files for credentials.
	SecretsPassOff bool `yaml:"secrets_pass_off,omitempty" json:"secrets_pass_off"`
	// MCPOff switches the Tools layer off: no MCP server is dialled and none of their tools is offered.
	MCPOff bool `yaml:"mcp_off,omitempty" json:"mcp_off"`
	// MCPServers are the MCP servers the owner listed (ADR-0069). The stack reads and writes them through its Config port, so this shape is the
	// stack's own: a field the stack adds must be added here too, or a save would drop it (a test round-trips the two).
	MCPServers []MCPServerSetting `yaml:"mcp_servers,omitempty" json:"mcp_servers"`
	// SourcesOff switches the HTTP sources off; Sources are the ones the owner saved (plan sources-and-panels). Same rule as MCPServers: the
	// shape is the stack's own, and a test round-trips the two.
	SourcesOff bool                `yaml:"sources_off,omitempty" json:"sources_off"`
	Sources    []HTTPSourceSetting `yaml:"http_sources,omitempty" json:"http_sources"`
	// PanelsOff switches the dashboard panels off; Panels are the ones the owner saved.
	PanelsOff bool           `yaml:"panels_off,omitempty" json:"panels_off"`
	Panels    []PanelSetting `yaml:"panels,omitempty" json:"panels"`
	// ValueWatches are the lines the owner drew over a number a source's read picks (ADR-0110). Same rule as MCPServers.
	ValueWatches []ValueWatchSetting `yaml:"value_watches,omitempty" json:"value_watches"`
	// Scripts are the model-built transforms the owner saved over a source's answer (ADR-0152), and RemovedScripts is the shelf of the last few
	// the owner removed. Same rule as MCPServers: without these fields every save of a script was dropped here, unseen.
	Scripts        []ScriptSetting `yaml:"scripts,omitempty" json:"scripts"`
	RemovedScripts []ScriptSetting `yaml:"removed_scripts,omitempty" json:"removed_scripts"`
}

// ScriptSetting is one saved script as the Agents stack keeps it. Paths is the recorded shape of the data the script was built on (any JSON),
// kept as a generic value so the YAML file holds it as plain structure; Code is the builder's text, run only by the core.
type ScriptSetting struct {
	ID      string `yaml:"id" json:"id"`
	Title   string `yaml:"title" json:"title"`
	Request string `yaml:"request" json:"request"`
	Source  string `yaml:"source" json:"source"`
	// SourceKind says what Source names: "mcp" for a saved read of an MCP server, empty for an HTTP source (ADR-0154).
	SourceKind string `yaml:"source_kind,omitempty" json:"source_kind,omitempty"`
	Read       string `yaml:"read" json:"read"`
	Code       string `yaml:"code" json:"code"`
	Paths      any    `yaml:"paths,omitempty" json:"paths"`
	// Off says the owner switched the script off: it runs nothing until switched on.
	Off bool `yaml:"off,omitempty" json:"off,omitempty"`
	// Calls are the MCP tool calls a script of kind "mcp-calls" reads, each with its arguments fixed when the owner saved the script (a step-up save).
	Calls []ScriptCallSetting `yaml:"calls,omitempty" json:"calls,omitempty"`
	// Choices are the lists a panel on the script may offer, their values approved with the calls (ADR-0162).
	Choices []PanelChoiceSetting `yaml:"choices,omitempty" json:"choices,omitempty"`
	// SavedAt is when this code was saved (RFC 3339, UTC); empty for a script saved before dates were kept.
	SavedAt string `yaml:"saved_at,omitempty" json:"saved_at,omitempty"`
}

// ScriptCallSetting is one MCP tool call a saved script makes to get its input. Args is generic JSON, kept as a plain value so the YAML file holds structure.
type ScriptCallSetting struct {
	Name   string                  `yaml:"name" json:"name"`
	Server string                  `yaml:"server" json:"server"`
	Tool   string                  `yaml:"tool" json:"tool"`
	Args   any                     `yaml:"args,omitempty" json:"args,omitempty"`
	Fields []SavedReadFieldSetting `yaml:"fields,omitempty" json:"fields,omitempty"`
}

// ValueWatchSetting is one value watch as the Agents stack keeps it: which read and picked value, the line and how often.
type ValueWatchSetting struct {
	ID      string  `yaml:"id" json:"id"`
	Label   string  `yaml:"label" json:"label"`
	Source  string  `yaml:"source" json:"source"`
	Read    string  `yaml:"read" json:"read"`
	Field   string  `yaml:"field" json:"field"`
	Op      string  `yaml:"op" json:"op"`
	Value   float64 `yaml:"value,omitempty" json:"value,omitempty"`
	Every   int     `yaml:"every" json:"every"`
	Enabled bool    `yaml:"enabled" json:"enabled"`
}

// HTTPSourceSetting is one HTTP source as the Agents stack keeps it (ADR-0098): a service's base address, its sign-in (the value sealed) and
// its named reads.
type HTTPSourceSetting struct {
	Name    string          `yaml:"name" json:"name"`
	About   string          `yaml:"about,omitempty" json:"about,omitempty"`
	URL     string          `yaml:"url" json:"url"`
	Enabled bool            `yaml:"enabled" json:"enabled"`
	Auth    ToolAuthSetting `yaml:"auth,omitempty" json:"auth,omitzero"`
	// SignIn is the sign-in steps of a source whose auth kind is steps (ADR-0149): no secret, only the secrets' names (their values are sealed
	// together in Auth.Sealed), the plain values, the steps and the headers every read sends.
	SignIn *SourceSignInSetting `yaml:"sign_in,omitempty" json:"sign_in,omitempty"`
	// CertPEM is the one certificate an https service must present (ADR-0111): public text, kept beside the address.
	CertPEM string              `yaml:"cert_pem,omitempty" json:"cert_pem,omitempty"`
	Reads   []SourceReadSetting `yaml:"reads,omitempty" json:"reads,omitempty"`
	// Every is, in seconds, the least time between two requests for one read; PanelsOnly keeps the source off the chat (ADR-0146).
	Every      int  `yaml:"every,omitempty" json:"every,omitempty"`
	PanelsOnly bool `yaml:"panels_only,omitempty" json:"panels_only,omitempty"`
	// Category is the heading the screen lists the source under.
	Category string `yaml:"category,omitempty" json:"category,omitempty"`
}

// SourceSignInSetting is a source's sign-in steps, as the Agents stack keeps them (sources.SignIn).
type SourceSignInSetting struct {
	Secrets []string             `yaml:"secrets" json:"secrets"`
	Values  []SignInValueSetting `yaml:"values,omitempty" json:"values,omitempty"`
	Steps   []SignInStepSetting  `yaml:"steps" json:"steps"`
	Send    []NameValueSetting   `yaml:"send" json:"send"`
	Limited []int                `yaml:"limited,omitempty" json:"limited,omitempty"`
}

// SignInValueSetting is a plain value of a sign-in (no secret) and the choices the form offers for it.
type SignInValueSetting struct {
	Name    string   `yaml:"name" json:"name"`
	Value   string   `yaml:"value" json:"value"`
	Choices []string `yaml:"choices,omitempty" json:"choices,omitempty"`
}

// SignInStepSetting is one request of a sign-in: its address, how it sends its fields, its headers, the results it keeps and the answers the
// owner gave words to.
type SignInStepSetting struct {
	Name    string                `yaml:"name" json:"name"`
	Method  string                `yaml:"method" json:"method"`
	URL     string                `yaml:"url" json:"url"`
	Body    string                `yaml:"body,omitempty" json:"body,omitempty"`
	Fields  []NameValueSetting    `yaml:"fields,omitempty" json:"fields,omitempty"`
	Headers []NameValueSetting    `yaml:"headers,omitempty" json:"headers,omitempty"`
	Results []SignInResultSetting `yaml:"results" json:"results"`
	Errors  []SignInErrorSetting  `yaml:"errors,omitempty" json:"errors,omitempty"`
}

// NameValueSetting is a field or a header of a sign-in step, or a header every read sends.
type NameValueSetting struct {
	Name  string `yaml:"name" json:"name"`
	Value string `yaml:"value" json:"value"`
}

// SignInResultSetting is a value a step keeps from its answer.
type SignInResultSetting struct {
	Name  string `yaml:"name" json:"name"`
	From  string `yaml:"from,omitempty" json:"from,omitempty"`
	Path  string `yaml:"path" json:"path"`
	Plain bool   `yaml:"plain,omitempty" json:"plain,omitempty"`
}

// SignInErrorSetting is an answer of a step the owner gave words to.
type SignInErrorSetting struct {
	Path   string `yaml:"path" json:"path"`
	Equals string `yaml:"equals" json:"equals"`
	Says   string `yaml:"says" json:"says"`
}

// SourceReadSetting is one read of a source: its name, its path under the base address, what it answers and the values picked from it.
type SourceReadSetting struct {
	Name string `yaml:"name" json:"name"`
	// From names the read of the same source whose picked values fill the {label} places in Path (ADR-0110).
	From  string `yaml:"from,omitempty" json:"from,omitempty"`
	Path  string `yaml:"path" json:"path"`
	About string `yaml:"about,omitempty" json:"about,omitempty"`
	// Method is "" (GET) or POST; Body is the fixed JSON a POST read sends (ADR-0115).
	Method string               `yaml:"method,omitempty" json:"method,omitempty"`
	Body   string               `yaml:"body,omitempty" json:"body,omitempty"`
	Fields []SourceFieldSetting `yaml:"fields,omitempty" json:"fields,omitempty"`
}

// SourceFieldSetting is one value of a read: its label, its path in the answer and its unit.
type SourceFieldSetting struct {
	Label string `yaml:"label" json:"label"`
	Path  string `yaml:"path" json:"path"`
	Unit  string `yaml:"unit,omitempty" json:"unit,omitempty"`
}

// PanelSetting is one dashboard panel as the Agents stack keeps it.
type PanelSetting struct {
	ID     string              `yaml:"id" json:"id"`
	Title  string              `yaml:"title" json:"title"`
	Every  int                 `yaml:"every,omitempty" json:"every,omitempty"`
	Manual bool                `yaml:"manual,omitempty" json:"manual,omitempty"`
	Pieces []PanelPieceSetting `yaml:"pieces" json:"pieces"`
	// Widget is the id of the code the panel runs instead of drawing pieces (ADR-0159); the code is in the stack's own file.
	Widget string `yaml:"widget,omitempty" json:"widget,omitempty"`
	// Actions are the panel's buttons (ADR-0099).
	Actions []PanelActionSetting `yaml:"actions,omitempty" json:"actions,omitempty"`
	// Choices are the lists the owner picks from on the card (ADR-0162).
	Choices []PanelChoiceSetting `yaml:"choices,omitempty" json:"choices,omitempty"`
}

// PanelChoiceSetting is one list of a panel or a script: the argument it sets, its words, and the values the owner approved for it.
type PanelChoiceSetting struct {
	Name    string               `yaml:"name" json:"name"`
	Label   string               `yaml:"label" json:"label"`
	Options []PanelOptionSetting `yaml:"options" json:"options"`
}

// PanelOptionSetting is one entry of a list. Value is any JSON, kept as a plain value so the YAML file holds structure.
type PanelOptionSetting struct {
	Label string `yaml:"label" json:"label"`
	Value any    `yaml:"value" json:"value"`
}

// PanelActionSetting is one button of a panel: its label, the MCP tool it calls, the arguments it always calls it with, and the values the
// owner types at each press.
type PanelActionSetting struct {
	Label  string              `yaml:"label" json:"label"`
	Tool   string              `yaml:"tool" json:"tool"`
	Args   map[string]any      `yaml:"args,omitempty" json:"args,omitempty"`
	Inputs []PanelInputSetting `yaml:"inputs,omitempty" json:"inputs,omitempty"`
}

// PanelInputSetting is one value a button asks for at the press: the argument it fills, its label, and text or number.
type PanelInputSetting struct {
	Name  string `yaml:"name" json:"name"`
	Label string `yaml:"label" json:"label"`
	Kind  string `yaml:"kind" json:"kind"`
}

// PanelPieceSetting is one piece of a panel: the tool, the arguments it is always called with, and the paths of what it shows.
type PanelPieceSetting struct {
	Kind    string               `yaml:"kind" json:"kind"`
	Title   string               `yaml:"title" json:"title"`
	Tool    string               `yaml:"tool" json:"tool"`
	Args    map[string]any       `yaml:"args,omitempty" json:"args,omitempty"`
	Path    string               `yaml:"path,omitempty" json:"path,omitempty"`
	Unit    string               `yaml:"unit,omitempty" json:"unit,omitempty"`
	Good    []string             `yaml:"good,omitempty" json:"good,omitempty"`
	Label   string               `yaml:"label,omitempty" json:"label,omitempty"`
	Value   string               `yaml:"value,omitempty" json:"value,omitempty"`
	X       string               `yaml:"x,omitempty" json:"x,omitempty"`
	Columns []PanelColumnSetting `yaml:"columns,omitempty" json:"columns,omitempty"`
	Time    string               `yaml:"time,omitempty" json:"time,omitempty"`
}

// PanelColumnSetting is one column of a table piece.
type PanelColumnSetting struct {
	Label string `yaml:"label" json:"label"`
	Path  string `yaml:"path" json:"path"`
	Unit  string `yaml:"unit,omitempty" json:"unit,omitempty"`
}

// MCPServerSetting is one MCP server as the Agents stack keeps it. The sign-in value is sealed by the stack's vault and never stored in the clear.
type MCPServerSetting struct {
	Name    string          `yaml:"name" json:"name"`
	URL     string          `yaml:"url" json:"url"`
	Enabled bool            `yaml:"enabled" json:"enabled"`
	Trust   string          `yaml:"trust,omitempty" json:"trust,omitempty"`
	Auth    ToolAuthSetting `yaml:"auth,omitempty" json:"auth,omitzero"`
	CACert  string          `yaml:"ca_cert,omitempty" json:"ca_cert,omitempty"`
	// CertPEM is the one certificate an https server must present (ADR-0111, ADR-0113): public text, kept beside the address.
	CertPEM       string   `yaml:"cert_pem,omitempty" json:"cert_pem,omitempty"`
	DisabledTools []string `yaml:"disabled_tools,omitempty" json:"disabled_tools,omitempty"`
	PanelTools    []string `yaml:"panel_tools,omitempty" json:"panel_tools,omitempty"`
	// Reads are the tool calls the owner fixed on this server for a script to read (ADR-0154).
	Reads []SavedReadSetting `yaml:"reads,omitempty" json:"reads,omitempty"`
}

// SavedReadSetting is one saved MCP read as the Agents stack keeps it. Args is the call's arguments (any JSON, kept as a generic value so the YAML
// file holds plain structure).
type SavedReadSetting struct {
	Name   string                  `yaml:"name" json:"name"`
	Tool   string                  `yaml:"tool" json:"tool"`
	Args   any                     `yaml:"args,omitempty" json:"args,omitempty"`
	About  string                  `yaml:"about,omitempty" json:"about,omitempty"`
	Fields []SavedReadFieldSetting `yaml:"fields,omitempty" json:"fields,omitempty"`
}

// SavedReadFieldSetting is one value a saved read picks: its label, its path in the answer and an optional unit.
type SavedReadFieldSetting struct {
	Label string `yaml:"label" json:"label"`
	Path  string `yaml:"path" json:"path"`
	Unit  string `yaml:"unit,omitempty" json:"unit,omitempty"`
}

// ToolAuthSetting is how an MCP server or an HTTP source is signed in to: none, a bearer token, a user and password (basic), one named header, or (a source only)
// a key in one named query parameter. Header names the header or the parameter. Sealed is the value, encrypted.
type ToolAuthSetting struct {
	Kind   string `yaml:"kind,omitempty" json:"kind"`
	Header string `yaml:"header,omitempty" json:"header,omitempty"`
	Sealed string `yaml:"sealed,omitempty" json:"sealed,omitempty"`
	// TokenPath and Scheme belong to a source's exchange sign-in (ADR-0146): where the key is traded for a token, and the word before the key.
	TokenPath string `yaml:"token_path,omitempty" json:"token_path,omitempty"`
	Scheme    string `yaml:"scheme,omitempty" json:"scheme,omitempty"`
}
