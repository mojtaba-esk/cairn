package generate

import (
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func TestParseCitations(t *testing.T) {
	t.Parallel()
	hits := []store.Chunk{
		{ID: uuid.New(), Path: "runbooks/payments-db.md", StartLine: 10, EndLine: 20},
		{ID: uuid.New(), Path: "runbooks/auth.md", StartLine: 1, EndLine: 4},
	}
	r := ParseCitations("Promote the replica [1]. Then check lag [2].", hits)
	if r.InvalidCitations || len(r.Citations) != 2 {
		t.Fatalf("%+v", r)
	}
	bad := ParseCitations("See [9].", hits)
	if !bad.InvalidCitations {
		t.Fatal("expected invalid")
	}
}

func TestAbstainEmpty(t *testing.T) {
	t.Parallel()
	if !ShouldAbstain("anything", nil, 0.01, 0.2) {
		t.Fatal("empty should abstain")
	}
}

func TestAbstainLowCoverage(t *testing.T) {
	t.Parallel()
	hits := []store.Chunk{{ID: uuid.New(), Text: "fail over the payments database by promoting the replica", Score: 0.03}}
	if !ShouldAbstain("What is our enterprise pricing?", hits, 0.01, 0.25) {
		t.Fatal("unrelated question should abstain")
	}
	if ShouldAbstain("How do I fail over the payments database replica?", hits, 0.01, 0.25) {
		t.Fatal("related question should not abstain")
	}
}

func FuzzCitations(f *testing.F) {
	f.Add("hello [1] world")
	f.Fuzz(func(_ *testing.T, s string) {
		_ = ParseCitations(s, []store.Chunk{{ID: uuid.New()}})
	})
}
