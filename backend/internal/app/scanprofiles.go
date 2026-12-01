package app

import (
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/netaudit"
)

// profileOffFix is what the capabilities tool says for a scan profile the operator switched off.
const profileOffFix = "The owner switched this scan type off: it is switched on in Network, Settings, Scanning (it asks for their passphrase)."

// scanProfiles is the scan profiles as the capabilities tool lists them: the closed table in the core, each with whether the
// operator left it on. The list is read for every call, so a change applies at once.
func scanProfiles(scope *netaudit.Scope) func() []capabilities.Profile {
	return func() []capabilities.Profile {
		var out []capabilities.Profile
		for _, p := range netaudit.Profiles(scope.ProfileOn) {
			item := capabilities.Profile{Name: string(p.Mode), Label: p.Label, Purpose: p.Purpose, Sends: p.Sends, On: p.On}
			if !p.On {
				item.Fix = profileOffFix
			}
			out = append(out, item)
		}
		return out
	}
}
