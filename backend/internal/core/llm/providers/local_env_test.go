package providers

import (
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/platform/paths"
)

func TestModelServerEnv_AddsTheOwnersVariablesAndDropsTheMasterKey(t *testing.T) {
	t.Setenv(paths.EnvMasterKey, strings.Repeat("ab", 32))
	for _, extra := range []map[string]string{nil, {"CUDA_VISIBLE_DEVICES": "0"}} {
		env := modelServerEnv(nil, extra)
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, paths.EnvMasterKey) }) {
			t.Errorf("extra %v: the model server got the master key", extra)
		}
		if len(extra) > 0 && !slices.Contains(env, "CUDA_VISIBLE_DEVICES=0") {
			t.Error("the owner's variable is missing")
		}
	}
	if got := modelServerEnv([]string{"A=1"}, map[string]string{"B": "2"}); !slices.Equal(got, []string{"A=1", "B=2"}) {
		t.Errorf("got %v", got)
	}
}
