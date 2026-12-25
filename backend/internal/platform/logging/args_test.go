package logging

import (
	"slices"
	"testing"
)

func TestMaskArgs(t *testing.T) {
	for name, tc := range map[string]struct{ in, want []string }{
		"value after the flag": {[]string{"-c", "4096", "--api-key", "k", "--jinja"}, []string{"-c", "4096", "--api-key", "[hidden]", "--jinja"}},
		"joined value":         {[]string{"--hf-token=t"}, []string{"--hf-token=[hidden]"}},
		"short flag":           {[]string{"-hft", "t"}, []string{"-hft", "[hidden]"}},
		"value with a dash":    {[]string{"--api-key", "-k"}, []string{"--api-key", "[hidden]"}},
		"flag with no value":   {[]string{"--api-key"}, []string{"--api-key"}},
		"a file is no secret":  {[]string{"--api-key-file", "/x"}, []string{"--api-key-file", "/x"}},
	} {
		t.Run(name, func(t *testing.T) {
			before := slices.Clone(tc.in)
			if got := MaskArgs(tc.in); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if !slices.Equal(tc.in, before) {
				t.Error("the caller's arguments were changed")
			}
		})
	}
}
