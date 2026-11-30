package models

// GrantMode is what the assistant may do in a granted folder (ADR-0094).
type GrantMode string

const (
	GrantRead  GrantMode = "read"
	GrantWrite GrantMode = "write"
)

// FolderGrant is one folder the owner has granted beyond the workspace, kept in WorkspaceConfig.Grants (a workspace's own list, never part of
// its guardrail layer, so granting a folder never creates or changes a policy layer). Only the owner adds or widens one, through the signed-in step-up
// route; no tool call can.
type FolderGrant struct {
	Path string    `json:"path" yaml:"path"`
	Mode GrantMode `json:"mode" yaml:"mode"`
}

// Valid reports whether the mode is one of the two known modes. An unknown mode is read as read: the narrower of the two.
func (m GrantMode) Valid() bool { return m == GrantRead || m == GrantWrite }

// WithRoots returns c with the roots the tools read filled in from the workspace folder and the granted folders: the file tools get the
// workspace first (relative paths resolve against it) and every grant, with the read-only ones listed apart; the terminal gets the write
// grants only. The roots are derived on every read and never stored, so the one persisted list is WorkspaceConfig.Grants.
func (c AgentGuardrailsConfig) WithRoots(workspaceDir string, grants []FolderGrant) AgentGuardrailsConfig {
	var all, readOnly, external []string
	if workspaceDir != "" {
		all = append(all, workspaceDir)
	}
	for _, g := range grants {
		all = append(all, g.Path)
		if g.Mode == GrantWrite {
			external = append(external, g.Path)
		} else {
			readOnly = append(readOnly, g.Path)
		}
	}
	c.FileSystem.AllowedPaths = all
	c.FileSystem.ReadOnlyPaths = readOnly
	c.Terminal.AllowedExternalPaths = external
	c.Terminal.GrantedReadPaths = readOnly
	return c
}
