package retrieve

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
	"pgregory.net/rapid"
)

func TestRRFHandComputed(t *testing.T) {
	t.Parallel()
	a := store.Chunk{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Text: "a", Source: "vector"}
	b := store.Chunk{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Text: "b", Source: "vector"}
	c := store.Chunk{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), Text: "c", Source: "fts"}
	fused := RRFWithK(60, []store.Chunk{a, b}, []store.Chunk{c, a})
	if len(fused) != 3 {
		t.Fatalf("len %d", len(fused))
	}
	if fused[0].ID != a.ID {
		t.Fatalf("expected a first, got %s score %f", fused[0].Text, fused[0].Score)
	}
	// a: 1/61 + 1/62
	want := 1.0/61.0 + 1.0/62.0
	if diff := fused[0].Score - want; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("score %f want %f", fused[0].Score, want)
	}
}

func TestFTSQueryDropsStopwords(t *testing.T) {
	t.Parallel()
	got := FTSQuery("How do I fail over the payments database?")
	if got != "fail | over | payments | database" {
		t.Fatalf("got %q", got)
	}
	if FTSQuery("???") != "" {
		t.Fatalf("punctuation query should be empty, got %q", FTSQuery("???"))
	}
}

func TestFTSQueryRequiresNamedIdentifiers(t *testing.T) {
	t.Parallel()
	got := FTSQuery("What is MaxTxSize for app version 12?")
	if got != "maxtxsize" {
		t.Fatalf("got %q", got)
	}
	got = FTSQuery("v12 governance MinDeposit value")
	if got != "v12 | mindeposit" {
		t.Fatalf("got %q", got)
	}
	got = FTSQuery("How many bytes is a Celestia namespace ID?")
	if got == "id" || !strings.Contains(got, "namespace") {
		t.Fatalf("short all-caps token should not replace the query, got %q", got)
	}
}

func TestRRFProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 8).Draw(t, "n")
		list := make([]store.Chunk, n)
		for i := 0; i < n; i++ {
			list[i] = store.Chunk{ID: uuid.New(), Text: "x"}
		}
		out := RRFWithK(60, list)
		if len(out) != n {
			t.Fatalf("len %d want %d", len(out), n)
		}
		for i := 1; i < len(out); i++ {
			if out[i].Score > out[i-1].Score {
				t.Fatal("not sorted")
			}
		}
	})
}
