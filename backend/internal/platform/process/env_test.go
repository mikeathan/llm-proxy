package process

import (
	"context"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/platform/paths"
)

func TestChildrenNeverInheritTheMasterKey(t *testing.T) {
	t.Setenv(paths.EnvMasterKey, strings.Repeat("ab", 32))
	t.Setenv("LLMPROXY_ENV_TEST", "kept")
	for name, env := range map[string][]string{
		"inherited":     InheritedEnv(),
		"agent command": AgentCommand(context.Background(), "true").Env,
	} {
		if !slices.Contains(env, "LLMPROXY_ENV_TEST=kept") {
			t.Errorf("%s: the rest of the environment is missing", name)
		}
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, paths.EnvMasterKey) }) {
			t.Errorf("%s: holds the master key", name)
		}
	}
}
