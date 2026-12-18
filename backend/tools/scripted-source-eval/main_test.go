package main

import "testing"

func TestParseFlags(t *testing.T) {
	o, err := parseFlags([]string{"-model", "m", "-runs", "2", "-only", "sum-totals"})
	if err != nil || o.model != "m" || o.runs != 2 || o.only != "sum-totals" || o.cases != defaultCasesDir || o.temperature != defaultTemperature {
		t.Fatalf("%+v %v", o, err)
	}
	for _, args := range [][]string{{}, {"-model", "m", "-runs", "0"}, {"-nope"}} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("%v must be refused", args)
		}
	}
}
