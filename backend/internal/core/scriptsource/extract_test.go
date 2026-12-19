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
