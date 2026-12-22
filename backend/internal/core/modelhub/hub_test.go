package modelhub

import "testing"

func TestParseRepoID(t *testing.T) {
	for in, ok := range map[string]bool{
		"unsloth/Qwen3-8B-GGUF": true, " bartowski/x_y.z ": true,
		"": false, "gpt2": false, "../etc": false, "a/..": false, "a/b/c": false, "a/b c": false, "-a/b": false, "a/b?x=1": false,
	} {
		if _, err := ParseRepoID(in); (err == nil) != ok {
			t.Errorf("ParseRepoID(%q) err = %v, want ok %v", in, err, ok)
		}
	}
}

func TestRepoFromLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://huggingface.co/unsloth/Qwen3-8B-GGUF":                     "unsloth/Qwen3-8B-GGUF",
		"https://huggingface.co/unsloth/Qwen3-8B-GGUF/tree/main":           "unsloth/Qwen3-8B-GGUF",
		"http://www.huggingface.co/unsloth/Qwen3-8B-GGUF?show_file_info=x": "unsloth/Qwen3-8B-GGUF",
		"hf.co/unsloth/Qwen3-8B-GGUF:Q4_K_M":                               "unsloth/Qwen3-8B-GGUF",
		"https://huggingface.co/unsloth":                                   "",
		"https://example.com/unsloth/Qwen3-8B-GGUF":                        "",
		"qwen 8b": "",
	} {
		id, ok := repoFromLink(in)
		if ok != (want != "") || (ok && id.String() != want) {
			t.Errorf("repoFromLink(%q) = %v, %v, want %q", in, id, ok, want)
		}
	}
}

func TestSafeFilePath(t *testing.T) {
	for in, ok := range map[string]bool{
		"model.gguf": true, "Q8_0/model-00001-of-00002.gguf": true,
		"": false, "../model.gguf": false, "/etc/model.gguf": false, "a/../b.gguf": false, "a//b.gguf": false, ".hidden.gguf": false,
		`a\b.gguf`: false, "C:x.gguf": false, "a\nb.gguf": false,
	} {
		if safeFilePath(in) != ok {
			t.Errorf("safeFilePath(%q) = %v, want %v", in, !ok, ok)
		}
	}
}
