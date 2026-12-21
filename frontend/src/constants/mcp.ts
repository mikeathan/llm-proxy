import type { McpAuthKind, McpProblem, McpServerForm, McpStatus, McpTrust } from '../types/mcp'

// The Agents page's Tools tab (ADR-0069): the words for MCP servers, in plain English with the next step for every way a connection can fail.

export const MCP_ADD_LABEL = 'Add a server'
export const MCP_EMPTY_TITLE = 'No MCP servers'
export const MCP_EMPTY_BODY = 'Add the address of a server to give the agents its tools. A tool never runs without your say-so until you set its server to Allow.'
export const MCP_LOAD_FAILED_TITLE = 'MCP servers unavailable'
export const MCP_LOAD_FAILED_NEXT = 'Reload the page. If it stays this way, check that the service is running.'
export const MCP_OFF_TITLE = 'MCP servers are switched off'
export const MCP_OFF_BODY = 'No server is contacted and no tool is offered until the module is switched on.'
export const MCP_OFF_LINK = 'Switch it on the Modules tab'

export const MCP_TRUST_LABELS: Record<McpTrust, string> = { ask: 'Ask each time', allow: 'Allow' }
export const MCP_TRUST_HINTS: Record<McpTrust, string> = {
  ask: 'Every call of this server\'s tools waits for your approval. Automations and other unattended runs cannot use it.',
  allow: 'Calls run without asking, including in unattended runs. Choose this only for a server you trust.',
}
export const MCP_TRUST_LABEL = 'When an agent wants to use a tool'

export const MCP_AUTH_LABELS: Record<McpAuthKind, string> = { none: 'None', bearer: 'Bearer token', basic: 'Password', header: 'A header' }
export const MCP_AUTH_LABEL = 'Sign in with'

export const MCP_STATUS_LABELS: Record<McpStatus, string> = { connecting: 'Connecting', ready: 'Connected', stopped: 'Not working', off: 'Off' }

export const MCP_FIELD_NAME = 'Name'
export const MCP_FIELD_NAME_HINT = 'Lower-case letters, digits and hyphens. It starts the name of each tool, like mcp__name__tool.'
export const MCP_FIELD_URL = 'Address'
export const MCP_FIELD_URL_HINT = 'The MCP endpoint, usually ending in /mcp.'
export const MCP_FIELD_HEADER = 'Header name'
export const MCP_FIELD_SECRET_BEARER = 'Token'
export const MCP_FIELD_SECRET_HEADER = 'Header value'
/** The one field of a basic sign-in: typed as user:password, sealed whole. */
export const MCP_FIELD_SECRET_BASIC = 'User and password'
export const MCP_SECRET_BASIC_HINT = 'Type it as user:password.'
export const MCP_BASIC_FORMAT_ERROR = 'Type the user and the password with a colon between them, such as admin:password.'
export const MCP_SECRET_KEEP_HINT = 'A value is stored, sealed. Leave this empty to keep it; type a new one to replace it.'
export const MCP_SECRET_NEW_HINT = 'Stored sealed and never shown again.'
export const MCP_SECRET_PLACEHOLDER_STORED = 'Stored (leave empty to keep)'
export const MCP_ADVANCED_LABEL = 'Advanced'
export const MCP_FIELD_CA = 'Certificate authority file'
export const MCP_FIELD_CA_HINT = 'The full path of a .pem file, for a server whose certificate your own authority signed.'
export const MCP_HOST_CHANGED_HINT = 'The address changed, so type the sign-in value again: a stored value is never sent to another address.'

export const MCP_TEST_LABEL = 'Test connection'
export const MCP_SAVE_ADD = 'Add server'
export const MCP_SAVE_EDIT = 'Save changes'
export const MCP_CANCEL = 'Cancel'
export const MCP_EDIT = 'Edit'
export const MCP_REMOVE = 'Remove'
export const MCP_TOOLS_SHOW = 'Show tools'
export const MCP_TOOLS_HIDE = 'Hide tools'
export const MCP_NO_TOOLS = 'This server offers no tools.'
export const MCP_TOOL_OFF_HINT = 'A tool you switch off is not offered to the agents.'
export const MCP_PANEL_READ = 'Panels may read it'
export const MCP_PANEL_READ_HINT = 'This server asks before each call. Tick read-only tools a panel may call without asking; a chat still asks. Saving asks for your passphrase.'
export const MCP_TEST_RESULT_OK = 'Connected.'

// Reads saved for scripts (ADR-0154): one tool call with fixed arguments, run without asking.
export const MCP_READS_TITLE = 'Reads for scripts'
export const MCP_READS_HINT = 'A saved read is one tool call with fixed arguments. A script can be built over it, and it runs without asking, so the server must be set to Allow. Saving asks for your passphrase.'
export const MCP_READS_NEED_ALLOW = 'Set this server to Allow to save reads a script can use.'
export const MCP_READS_NONE = 'No reads saved yet.'
export const MCP_READ_ADD = 'Save a read'
export const MCP_READ_NAME = 'Name'
export const MCP_READ_TOOL = 'Tool'
export const MCP_READ_ARGS = 'Arguments (JSON)'
export const MCP_READ_ARGS_HINT = 'The arguments the tool is always called with, as one JSON object. Leave empty for none.'
export const MCP_READ_PARAMS = 'Arguments this tool takes'
export const MCP_READ_PARAM_REQUIRED = 'required'
export const MCP_READ_ABOUT = 'What it answers'
export const MCP_READ_TEST = 'Test the call'
export const MCP_READ_SAVE = 'Save read'
export const MCP_READ_CANCEL = 'Cancel'
export const MCP_READ_REMOVE = 'Remove read'
export const MCP_READ_ARGS_BAD = 'The arguments must be one JSON object, such as {"metric": "cpu"}.'
export const MCP_READ_NAME_BAD = 'Use lower-case letters, digits and hyphens, starting with a letter.'
export const MCP_READ_TOOL_BAD = 'Choose the tool to call.'
export const MCP_READ_FIELDS_LABEL = 'Values it picks'
export const MCP_READ_FIELDS_NONE = 'Pick values from the answer above, or leave none: a script then sees the whole answer.'
export const MCP_READ_NAME_PATTERN = /^[a-z][a-z0-9-]{0,23}$/
export const MCP_READ_MAX_FIELDS = 8

export const mcpToolCount = (n: number): string => (n === 1 ? '1 tool' : `${n} tools`)
export const mcpRemoveTitle = (name: string): string => `Remove ${name}?`
export const MCP_REMOVE_MESSAGE = 'The server and its stored sign-in value are deleted. Its tools stop being offered at once.'
export const mcpAddedToast = (name: string): string => `${name} added`
export const mcpSavedToast = (name: string): string => `${name} saved`
export const mcpRemovedToast = (name: string): string => `${name} removed`
export const MCP_ACTION_FAILED = 'The change could not be made.'
export const MCP_TEST_FAILED = 'The test could not be run.'

/** What to do about each way a connection can fail. A problem the screen has no advice for shows the backend's own words. */
export const MCP_PROBLEM_ADVICE: Record<McpProblem, string> = {
  unreachable: 'Check the address and that the server is running and reachable from this computer.',
  guard: 'Guardrails refused this address. Allow local network access (or internet access, for a public server) under Settings → Guardrails.',
  sign_in: 'The server wants a sign-in. Edit the server and give it the token or header it expects.',
  forbidden: 'The server did not accept the sign-in. Check that the token is the right one and has access.',
  not_mcp: 'The address answered, but not as an MCP server. Check the path; MCP servers usually end in /mcp.',
  tls: 'Untrusted certificate. Test the server to trust it by fingerprint, or add your own CA\'s file under Advanced.',
  timeout: 'The server took too long to answer. Try again; if it keeps happening, check the server.',
  version: 'This program cannot speak the version of MCP this server uses.',
  secret: 'The stored sign-in value could not be opened (the keys were reset). Edit the server and type it again.',
  sign_in_incomplete: 'The sign-in has no value. Edit the server and type the token or header value.',
  ca_file: 'The certificate authority file could not be read. Check the path and that the service may read it.',
  closed: 'The server closed the connection. It reconnects on its own.',
  too_many_tools: 'The server offers more tools than are shown. Switch off the ones the agents do not need.',
  invalid: 'The entry is not valid. Edit the server and fix the name or the address.',
}

export const blankMcpForm = (): McpServerForm => ({ name: '', url: '', trust: 'ask', auth_kind: 'none', auth_header: '', secret: '', ca_cert: '', cert_pem: '' })

/** The status tag's state for each status. */
export const MCP_STATUS_STATE = { connecting: 'running', ready: 'success', stopped: 'error', off: 'neutral' } as const

// The card the assistant shows for an MCP read it drafted (ADR-0154 amended): the exact call is what the owner approves by saving.
export const MCP_READ_DRAFT_TITLE = 'Draft MCP read · not saved yet'
export const MCP_READ_DRAFT_SAVED_TITLE = 'MCP read saved'
export const MCP_READ_DRAFT_NOTE = 'Saving asks for your passphrase and approves exactly this call, every time a script reads it. The assistant cannot save it for you.'
export const MCP_READ_DRAFT_SAVE = 'Save this read'
export const MCP_READ_DRAFT_NOT_NOW = 'Not now'
export const MCP_READ_DRAFT_BUILD = 'Build a script'
export const MCP_READ_DRAFT_CLOSE = 'Close'
export const MCP_READ_DRAFT_GONE = 'That server is no longer listed, so the read cannot be saved.'
export const MCP_READ_DRAFT_TAKEN = (name: string): string => `The server already has a read named ${name}: ask the assistant to draft it again under another name.`
export const MCP_READ_DRAFT_SAVED_NEXT = 'The read is saved. Build the script over it when you are ready: the assistant already has your request.'
export const MCP_READ_DRAFT_SENTENCE = (server: string, read: string): string => `The ${read} read of ${server} is saved. Build the script I asked for over it.`
export const MCP_READ_DRAFT_SAVE_FAILED = 'The read was not saved.'
