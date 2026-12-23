package scriptsource

import "testing"

func TestParseReply(t *testing.T) {
	cases := []struct {
		name string
		text string
		want Parsed
	}{
		{"python block", "Here:\n```python\nprint(1)\n```\nDone", Parsed{Kind: ReplyCode, Code: "print(1)\n"}},
		{"plain fence", "```\nprint(2)\n```", Parsed{Kind: ReplyCode, Code: "print(2)\n"}},
		{"first block wins", "```python\na\n```\n```python\nb\n```", Parsed{Kind: ReplyCode, Code: "a\n"}},
		{"shape quoted in a bare fence first", "The shape:\n```\n{\n  \"app\": [{\"bytes?\": number}]\n}\n```\n```python\nprint(4)\n```", Parsed{Kind: ReplyCode, Code: "print(4)\n"}},
		{"bare json fence alone is not a script", "```\n{\"a\": 1}\n```", Parsed{Kind: ReplyMalformed}},
		{"json block then python", "Shape:\n```json\n{\"a\": number}\n```\n\n```python\nprint(5)\n```", Parsed{Kind: ReplyCode, Code: "print(5)\n"}},
		{"capitalised language", "```Python\nprint(6)\n```", Parsed{Kind: ReplyCode, Code: "print(6)\n"}},
		{"text block then python", "```text\nnote\n```\nand then\n```python\nprint(7)\n```", Parsed{Kind: ReplyCode, Code: "print(7)\n"}},
		{"thinking is not the reply", "<think>\n```python\nprint(8)\n```\n</think>\nCANNOT: no size", Parsed{Kind: ReplyCannot, Reason: "no size"}},
		{"unclosed think is dropped", "<think>```python\nprint(9)\n```", Parsed{Kind: ReplyMalformed}},
		{"thinking the template opened itself", "Let me try:\n```python\nprint(\"draft\")\n```\nNo.\n</think>\n```python\nprint(11)\n```", Parsed{Kind: ReplyCode, Code: "print(11)\n"}},
		{"a fence never closed is half a script", "```python\nprint(10)", Parsed{Kind: ReplyMalformed}},
		{"a python block holding a document is no script", "```python\n{\"a\": number}\n```", Parsed{Kind: ReplyMalformed}},
		{"cannot line", "CANNOT: the shape has no shipping time", Parsed{Kind: ReplyCannot, Reason: "the shape has no shipping time"}},
		{"cannot after text", "Sorry.\n  CANNOT: no such field", Parsed{Kind: ReplyCannot, Reason: "no such field"}},
		{"code beats cannot", "CANNOT: x\n```python\nprint(3)\n```", Parsed{Kind: ReplyCode, Code: "print(3)\n"}},
		{"neither", "I think the answer is 4", Parsed{Kind: ReplyMalformed}},
		{"empty", "", Parsed{Kind: ReplyMalformed}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ParseReply(c.text); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestFenceLanguages(t *testing.T) {
	got := FenceLanguages("<think>```x\na\n```</think>```\nq\n```\n```JSON\n{}\n```\n```python\nprint(1)\n```")
	if got != "bare,json,python" {
		t.Fatalf("got %q", got)
	}
}

func TestParseMarkupReply_ModelsThatSplitOrQuoteTheirWidget(t *testing.T) {
	whole := "<div id=\"a\"></div>\n<script>\nlet a = 1\n</script>\n"
	for name, tc := range map[string]struct{ reply, want string }{
		"a quoted piece first":      {"First a box:\n```html\n<div></div>\n```\nAll of it:\n```html\n" + whole + "```\n", whole},
		"three languages, 3 blocks": {"```html\n<b id=\"n\"></b>\n```\n```css\nb { color: red }\n```\n```javascript\nlet n = 1\n```\n", "<style>\nb { color: red }\n</style>\n<b id=\"n\"></b>\n<script>\nlet n = 1\n</script>\n"},
		"a script it has already":   {"```html\n" + whole + "```\nUse it so:\n```js\nother()\n```\n", whole},
		"marked svg":                {"```svg\n<svg></svg>\n```\n", "<svg></svg>\n"},
	} {
		if got := ParseMarkupReply(tc.reply); got.Kind != ReplyCode || got.Code != tc.want {
			t.Errorf("%s: %q %q, want %q", name, got.Kind, got.Code, tc.want)
		}
	}
}

func TestCloseLastBlock(t *testing.T) {
	for in, want := range map[string]string{
		"```html\n<b>x</b>":            "```html\n<b>x</b>\n```\n",
		"```html\n<b>x</b>\n```\ndone": "```html\n<b>x</b>\n```\ndone",
		"no block":                     "no block",
	} {
		if got := CloseLastBlock(in); got != want {
			t.Errorf("CloseLastBlock(%q) = %q, want %q", in, got, want)
		}
	}
	if n := OpenBlockBytes("text\n```html\n12345"); n != 5 {
		t.Errorf("open bytes = %d", n)
	}
}

func TestEndsWhole(t *testing.T) {
	for in, want := range map[string]bool{
		"```html\n<b>x</b>\n```\nand then":                true,
		"```html\n<b>x</b>\n":                             false,
		"<p>no fence</p>":                                 false,
		"```html\n<i></i>\n```\nAll of it:\n```html\n<b>": false,
	} {
		if got := EndsWhole(in); got != want {
			t.Errorf("EndsWhole(%q) = %v", in, got)
		}
	}
}
