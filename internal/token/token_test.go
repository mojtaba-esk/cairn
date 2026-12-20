package token

import "testing"

func TestApproxCount(t *testing.T) {
	t.Parallel()
	c := Approx{}
	if got := c.Count(""); got != 0 {
		t.Fatalf("empty: %d", got)
	}
	if got := c.Count("abcd"); got != 1 {
		t.Fatalf("abcd: %d", got)
	}
	if got := c.Count("a"); got != 1 {
		t.Fatalf("short: %d", got)
	}
	if got := c.Count("abcdefgh"); got != 2 {
		t.Fatalf("eight runes: %d", got)
	}
}
