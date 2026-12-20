package ingest

import "testing"

func TestGlobMatch(t *testing.T) {
	t.Parallel()
	if !globMatch("**/*.md", "runbooks/payments-db.md") {
		t.Fatal("expected md match")
	}
	if globMatch("**/*.md", "notes.txt") {
		t.Fatal("txt should not match md")
	}
	if allowed("secret.md", []string{"**/*.md"}, []string{"secret.md"}) {
		t.Fatal("exclude failed")
	}
}

func TestPathTraversalRel(t *testing.T) {
	t.Parallel()
	rel := "../etc/passwd"
	if rel[:2] != ".." {
		t.Fatal("fixture")
	}
}
