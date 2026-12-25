package widgetsource

import (
	"strings"
	"testing"
)

// The first lines of the widget that failed as it opened (conv_20261223111946, LFM2.5 24B, 2026-12-23): typeof null is "object".
const typeofNullCode = `<script>
let saved = window.widgetMemory;
let state = {count: 0};
if (saved && typeof saved.value === 'object') {
  state.count = saved.value.count || 0;
}
</script>`

func TestCheck_AWidgetSurvivesAnEmptyMemory(t *testing.T) {
	cases := map[string]struct {
		code string
		bad  bool
	}{
		"typeof is no check for null":    {typeofNullCode, true},
		"read straight away":             {`<script>let n = widgetMemory.value.count</script>`, true},
		"of the window":                  {`<script>let n = window.widgetMemory.value['count']</script>`, true},
		"through a name":                 {"<script>const saved = widgetMemory.value;\nlet n = saved.count</script>", true},
		"undefined is not null":          {`<script>const s = widgetMemory.value; if (s !== undefined) n = s.count</script>`, true},
		"with a value to fall back on":   {`<script>const s = widgetMemory.value || {}; n = s.count || 0</script>`, false},
		"in brackets":                    {`<script>n = (widgetMemory.value || {}).count</script>`, false},
		"asked first":                    {`<script>const s = widgetMemory.value; if (s) n = s.count</script>`, false},
		"asked with typeof":              {`<script>const s = widgetMemory.value; if (s && typeof s === 'object') n = s.count</script>`, false},
		"typeof, then null":              {`<script>const s = widgetMemory.value; if (typeof s === 'object' && s !== null) n = s.count</script>`, false},
		"left when empty":                {"<script>function f() {\nconst s = widgetMemory.value\nif (!s) return\nn = s.count\n}</script>", false},
		"optional":                       {`<script>n = widgetMemory.value?.count ?? 0</script>`, false},
		"asked before it is given on":    {`<script>let s = { count: 0 }; if (widgetMemory.value) s = widgetMemory.value; n = s.count</script>`, false},
		"handed to a check of its own":   {`<script>const s = widgetMemory.value; if (valid(s)) n = s.count</script>`, false},
		"a failure that is caught":       {`<script>try { n = widgetMemory.value.count } catch { n = 0 }</script>`, false},
		"only saved":                     {`<script>widgetMemory.save({ count: 1 })</script>`, false},
		"another value":                  {`<script>n = input.value.length</script>`, false},
		"a comment":                      {"<script>// widgetMemory.value.count\n</script>", false},
		"a name that is part of another": {"<script>const s = widgetMemory.value;\nthis.s.x = 1; bass.y = 2</script>", false},
	}
	for name, c := range cases {
		if got := (Ask{}).Check(c.code).Words; (got != "") != c.bad || c.bad && !strings.Contains(got, "widgetMemory.value") {
			t.Errorf("%s: problem = %q, want one: %v", name, got, c.bad)
		}
	}
	if got := (Ask{}).Check(typeofNullCode); !strings.Contains(got.Words, "(line 5)") || !strings.Contains(got.Quoted, "state.count = saved.value.count") {
		t.Errorf("the line that fails is told: %+v", got)
	}
}

// The line a builder is told to copy passes the check it is held to.
func TestPrompt_ShowsHowToReadAnEmptyMemory(t *testing.T) {
	if _, user := (Ask{Request: "a list"}).Prompt(); !strings.Contains(user, safeRead) {
		t.Errorf("the prompt lacks %q:\n%s", safeRead, user)
	}
	if got := (Ask{}).Check("<script>" + safeRead + "; let n = saved.count</script>").Words; got != "" {
		t.Errorf("problem = %q", got)
	}
}
