package generate

import "testing"

func TestCleanRewrite(t *testing.T) {
	t.Parallel()
	if got := cleanRewrite("Query: namespace ID length bytes\nignore"); got != "namespace ID length bytes" {
		t.Fatalf("got %q", got)
	}
	if cleanRewrite("I don't know based on the indexed sources.") != "" {
		t.Fatal("abstain rewrite should be rejected")
	}
}
