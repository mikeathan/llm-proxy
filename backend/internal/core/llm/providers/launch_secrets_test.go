package providers

import (
	"slices"
	"testing"
)

func TestSecretsToEnv(t *testing.T) {
	args := []string{"-m", "/m.gguf", "--api-key", "a", "-c", "4096", "-hft", "old", "--hf-token", "new", "--api-key", "b,c"}
	before := slices.Clone(args)
	rest, env := secretsToEnv(args)
	if want := []string{"-m", "/m.gguf", "-c", "4096"}; !slices.Equal(rest, want) {
		t.Errorf("command line = %q, want %q", rest, want)
	}
	if want := []string{"HF_TOKEN=new", "LLAMA_API_KEY=a,b,c"}; !slices.Equal(env, want) {
		t.Errorf("environment = %q, want %q", env, want)
	}
	if !slices.Equal(args, before) {
		t.Error("the caller's arguments were changed: they are compared with later settings")
	}
}

func TestSecretsToEnv_LeavesOtherArgumentsAlone(t *testing.T) {
	args := []string{"--api-key-file", "/k", "--jinja", "--api-key"}
	if rest, env := secretsToEnv(args); !slices.Equal(rest, args) || len(env) != 0 {
		t.Errorf("got %q and %q", rest, env)
	}
}
