package main

import "testing"

func TestJSONEqual(t *testing.T) {
	cases := []struct {
		name      string
		got, want string
		equal     bool
	}{
		{"same", `{"a":1}`, `{"a":1}`, true},
		{"key order", `{"a":1,"b":2}`, `{"b":2,"a":1}`, true},
		{"float noise", `{"t":49596.36000000001}`, `{"t":49596.36}`, true},
		{"int and float", `{"n":3}`, `{"n":3.0}`, true},
		{"wrong rounding", `{"t":49596.4}`, `{"t":49596.36}`, false},
		{"list order matters", `[1,2]`, `[2,1]`, false},
		{"nested", `{"r":[{"n":"a","v":1.5}]}`, `{"r":[{"v":1.5,"n":"a"}]}`, true},
		{"null", `{"f":null}`, `{"f":null}`, true},
		{"null vs missing", `{"f":null}`, `{}`, false},
		{"string vs number", `{"n":"3"}`, `{"n":3}`, false},
		{"extra key", `{"a":1,"b":2}`, `{"a":1}`, false},
		{"trailing newline", "{\"a\":1}\n", `{"a":1}`, true},
		{"two documents", `{"a":1}{"a":1}`, `{"a":1}`, false},
		{"not json", `total: 3`, `{"a":1}`, false},
		{"empty", ``, `{"a":1}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := JSONEqual([]byte(c.got), []byte(c.want)); got != c.equal {
				t.Fatalf("got %v, want %v", got, c.equal)
			}
		})
	}
}
