package proxy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/models"
)

func TestResultCap_IsTheTurnsCapNeverBelowTheDefault(t *testing.T) {
	if got := ResultCap(context.Background()); got != MaxReturnChars {
		t.Errorf("no cap set: %d, want %d", got, MaxReturnChars)
	}
	if got := ResultCap(models.WithResultCap(context.Background(), 9000)); got != 9000 {
		t.Errorf("cap 9000: %d", got)
	}
	if got := ResultCap(models.WithResultCap(context.Background(), 100)); got != MaxReturnChars {
		t.Errorf("a cap below the default is raised to it: %d", got)
	}
}

func TestEncodedLen_CountsQuotesAndEscapes(t *testing.T) {
	if got := EncodedLen("ab"); got != 4 {
		t.Errorf("EncodedLen(ab) = %d, want 4", got)
	}
	// Two quotes, "a", a newline as two characters and "<" as a six-character escape.
	if got := EncodedLen("a\n<"); got != 11 {
		t.Errorf("EncodedLen with a newline and < = %d, want 11", got)
	}
}

func TestFitCount_KeepsTheMostItemsThatFit(t *testing.T) {
	render := func(n int) (string, error) { return strings.Repeat("x", n*10), nil }
	cases := []struct{ total, capChars, want int }{
		{total: 5, capChars: 1000, want: 5},  // all fit
		{total: 50, capChars: 102, want: 10}, // 100 x plus two quotes
		{total: 50, capChars: 101, want: 9},
		{total: 0, capChars: 10, want: 0},
	}
	for _, c := range cases {
		got, err := FitCount(c.total, c.capChars, render)
		if err != nil || got != c.want {
			t.Errorf("FitCount(%d, %d) = %d, %v; want %d", c.total, c.capChars, got, err, c.want)
		}
	}
}

func TestFitCount_PassesTheRenderError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := FitCount(3, 10, func(int) (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
