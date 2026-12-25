package providers

import (
	"slices"
	"strings"
)

// secretFlagEnv is the environment variable llama-server reads in place of each flag that carries a credential.
var secretFlagEnv = map[string]string{
	"--api-key":  "LLAMA_API_KEY",
	"--hf-token": "HF_TOKEN",
	"-hft":       "HF_TOKEN",
}

// secretsToEnv takes credentials off a model server's command line, which every program on the computer can read while it runs, and returns
// them as environment variables, which only the server's own user can. Several --api-key values are all accepted, so they are joined as
// llama-server joins them; of several tokens the last one counts. args is not changed.
func secretsToEnv(args []string) (rest, env []string) {
	values := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, secret := secretFlagEnv[args[i]]
		if !secret || i+1 >= len(args) {
			rest = append(rest, args[i])
			continue
		}
		i++
		if old := values[name]; old != "" && name == "LLAMA_API_KEY" {
			values[name] = strings.Join([]string{old, args[i]}, ",")
			continue
		}
		values[name] = args[i]
	}
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	slices.Sort(env)
	return rest, env
}
