package process

import (
	"os"
	"strings"

	"llm-proxy/internal/platform/paths"
)

// InheritedEnv is this service's environment for a child process, without the master key and without where it lies: a model
// server or a GPU tool has no use for the key that opens every saved credential. Use it wherever a child inherits the environment, never
// os.Environ (a nil exec.Cmd.Env inherits everything too).
func InheritedEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if name != paths.EnvMasterKey && name != paths.EnvMasterKeyFile && name != paths.EnvCredentials {
			out = append(out, kv)
		}
	}
	return out
}
