package process

import (
	"os"
	"slices"
	"strings"

	"llm-proxy/internal/platform/paths"
)

// ownSecrets are the names in this service's environment that are its own keys, or say where one lies. They are exact names, not a pattern
// such as "anything with TOKEN in it": the jail's runner filters a child's finished environment with this list too, so a pattern would
// silently drop a variable the owner allowed, and a model server may need a token of its own (HF_TOKEN).
var ownSecrets = []string{
	paths.EnvMasterKey, paths.EnvMasterKeyFile, paths.EnvCredentials,
	"LLM_PROXY_TOKEN", // the admin token scripts and evals use; it is here when the service was started from the owner's own shell
	"SERVICE_CLIENT_ID", "SERVICE_CLIENT_SECRET",
}

// InheritedEnv is this service's environment for a child process, without the service's own keys (ownSecrets): a model
// server or a GPU tool has no use for the key that opens every saved credential. Use it wherever a child inherits the environment, never
// os.Environ (a nil exec.Cmd.Env inherits everything too).
func InheritedEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(ownSecrets, name) {
			out = append(out, kv)
		}
	}
	return out
}
