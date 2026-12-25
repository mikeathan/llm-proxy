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
	t.Setenv(paths.EnvMasterKeyFile, "/run/credentials/x/master.key")
	t.Setenv(paths.EnvCredentials, "/run/credentials/x")
	t.Setenv("LLMPROXY_ENV_TEST", "kept")
	for name, env := range map[string][]string{
		"inherited":     InheritedEnv(),
		"agent command": AgentCommand(context.Background(), "true").Env,
	} {
		if !slices.Contains(env, "LLMPROXY_ENV_TEST=kept") {
			t.Errorf("%s: the rest of the environment is missing", name)
		}
		if slices.ContainsFunc(env, func(kv string) bool {
			return strings.HasPrefix(kv, paths.EnvMasterKey) || strings.HasPrefix(kv, paths.EnvCredentials)
		}) {
			t.Errorf("%s: holds the master key or says where it is", name)
		}
	}
}

// The service's own credentials are of no use to a child; a credential the owner has for another program (a model hub's token) is not ours to drop.
func TestChildrenNeverInheritTheServicesOwnCredentials(t *testing.T) {
	own := []string{"LLM_PROXY_TOKEN", "SERVICE_CLIENT_ID", "SERVICE_CLIENT_SECRET"}
	for _, name := range own {
		t.Setenv(name, "canary")
	}
	t.Setenv("HF_TOKEN", "for the model server")
	env := InheritedEnv()
	for _, name := range own {
		if slices.Contains(env, name+"=canary") {
			t.Errorf("a child inherits %s", name)
		}
	}
	if !slices.Contains(env, "HF_TOKEN=for the model server") {
		t.Error("a variable that is not the service's own was dropped")
	}
}
