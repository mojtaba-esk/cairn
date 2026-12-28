package retrieve

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func TestRankHeadingsPromotesOverlap(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Signing"}, HeadingAnchor: "signing", Text: "configure the signer", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Prerequisites"}, HeadingAnchor: "prerequisites", Text: "the default listen port is 7980", Score: 0.02},
	}
	got := RankHeadings("default Fibre server listen port", hits)
	if got[0].HeadingAnchor != "prerequisites" {
		t.Fatalf("got %s", got[0].HeadingAnchor)
	}
}

func TestRankHeadingsUsesBodyWhenHeadingsTie(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "blob.GovMaxSquareSize 256", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "gov.MinDeposit 10_000_000_000 utia", Score: 0.02},
	}
	got := RankHeadings("v12 governance MinDeposit value", hits)
	if got[0].Text != "gov.MinDeposit 10_000_000_000 utia" {
		t.Fatalf("got %s", got[0].Text)
	}
}

func TestRankHeadingsStable(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "blob.GovMaxSquareSize 256 Governance parameter", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "gov.MinDeposit 10_000_000_000 utia", Score: 0.02},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Global parameters"}, HeadingAnchor: "global-parameters", Text: "Parameter Value Summary", Score: 0.02},
	}
	first := RankHeadings("v12 governance MinDeposit value", hits)
	for i := 0; i < 20; i++ {
		got := RankHeadings("v12 governance MinDeposit value", hits)
		for j := range first {
			if got[j].ID != first[j].ID {
				t.Fatalf("unstable rank at %d", j)
			}
		}
	}
}

func TestRankHeadingsKeepsDocumentOrder(t *testing.T) {
	t.Parallel()
	first, second := uuid.New(), uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: first, HeadingTrail: []string{"Signing"}, HeadingAnchor: "signing", Text: "configure the signer", Score: 0.03},
		{ID: uuid.New(), DocumentID: second, HeadingTrail: []string{"Version 12"}, HeadingAnchor: "version-12", Text: "upgrade notes", Score: 0.02},
	}
	got := RankHeadings("MaxTxSize for app version 12", hits)
	if got[0].DocumentID != first {
		t.Fatalf("document order changed: %s", got[0].HeadingAnchor)
	}
}

func TestRankHeadingsPrefersBodyFactOverHeadingWord(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Prebuilt binaries"}, HeadingAnchor: "prebuilt-binaries", Text: "download the release archive", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Prerequisites"}, HeadingAnchor: "prerequisites", Text: "embedded binaries require glibc 2.38", Score: 0.02},
	}
	got := RankHeadings("glibc version for the embedded binaries", hits)
	if got[0].HeadingAnchor != "prerequisites" {
		t.Fatalf("got %s", got[0].HeadingAnchor)
	}
}

func TestRankHeadingsUsesDocumentIDF(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Version"}, HeadingAnchor: "version", Text: "the namespace version is one byte", Score: 0.03},
	}
	for i := 0; i < 12; i++ {
		hits = append(hits, store.Chunk{
			ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Reserved namespaces"}, HeadingAnchor: "reserved-namespaces",
			Text: "reserved namespace bytes", Score: 0.02,
		})
	}
	hits = append(hits, store.Chunk{
		ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"ID"}, HeadingAnchor: "id",
		Text: "the namespace ID is a 28 byte identifier", Score: 0.02,
	})
	got := RankHeadings("how many bytes is a namespace ID", hits)
	if got[0].HeadingAnchor != "id" {
		t.Fatalf("got %s", got[0].HeadingAnchor)
	}
}

func TestRankHeadingsKeepsCLIFlag(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"If a run fails"}, HeadingAnchor: "if-a-run-fails", Text: "run the same command again with the same flags", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Before you start"}, HeadingAnchor: "before-you-start", Text: "a rollback deeper than 100 heights needs --force", Score: 0.02},
	}
	got := RankHeadings("when does a node rollback require the --force flag", hits)
	if got[0].HeadingAnchor != "before-you-start" {
		t.Fatalf("got %s", got[0].HeadingAnchor)
	}
}

func TestRankHeadingsKeepsShortIdentifier(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Abstract"}, HeadingAnchor: "abstract", Text: "a namespace identifies a subset of block data", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"ID"}, HeadingAnchor: "id", Text: "the namespace ID is a 28 byte identifier", Score: 0.02},
	}
	got := RankHeadings("how many bytes is a namespace ID", hits)
	if got[0].HeadingAnchor != "id" {
		t.Fatalf("got %s", got[0].HeadingAnchor)
	}
}

func TestPreferFactChunksPicksMatchingTableRow(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, Path: "parameters.md", HeadingAnchor: "module-parameters", Text: "## Module parameters"},
		{ID: uuid.New(), DocumentID: doc, Path: "parameters.md", HeadingAnchor: "module-parameters", Text: "| gov.MinDeposit | 10_000_000_000 utia |"},
		{ID: uuid.New(), DocumentID: doc, Path: "parameters.md", HeadingAnchor: "module-parameters", Text: "| gov.Quorum | 0.334 |"},
	}
	got := PreferFactChunks("What is the v12 governance MinDeposit?", hits)
	if !strings.Contains(got[0].Text, "MinDeposit") {
		t.Fatalf("got %q", got[0].Text)
	}
}

func TestRankHeadingsPrefersAskedIdentifierOverGovernanceWord(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "| blob.GovMaxSquareSize | 256 | Governance parameter for the maximum square size |", Score: 0.03},
		{ID: uuid.New(), DocumentID: doc, HeadingTrail: []string{"Module parameters"}, HeadingAnchor: "module-parameters", Text: "| gov.MinDeposit | 10_000_000_000 utia | Minimum deposit for a proposal |", Score: 0.02},
	}
	got := RankHeadings("v12 governance MinDeposit value What is the v12 governance MinDeposit?", hits)
	if !strings.Contains(got[0].Text, "MinDeposit") {
		t.Fatalf("got %s", got[0].Text)
	}
	packed := PreferFactChunks("v12 governance MinDeposit value What is the v12 governance MinDeposit?", got)
	if !strings.Contains(packed[0].Text, "MinDeposit") {
		t.Fatalf("packed %s", packed[0].Text)
	}
}

func TestIdentifierMatchIgnoresShortSubstringHits(t *testing.T) {
	t.Parallel()
	if identifierInText("the consensus process keeps parameters", "PR") {
		t.Fatal("PR must not match process or parameters")
	}
	if !identifierInText("a High PR needs review", "PR") {
		t.Fatal("PR should match the token PR")
	}
	if !identifierInText("Parameters v12", "12") {
		t.Fatal("version 12 should match v12")
	}
	if identifierInText("SHARE_SIZE 512", "12") {
		t.Fatal("12 must not match 512")
	}
}

func TestPromoteIdentifierDocumentsPrefersAskedVersion(t *testing.T) {
	t.Parallel()
	v11, v12, adr := uuid.New(), uuid.New(), uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: adr, Path: "adr.md", HeadingAnchor: "context", Text: "block size context", Score: 0.03},
		{ID: uuid.New(), DocumentID: v11, Path: "parameters_v11.md", HeadingTrail: []string{"Parameters v11"}, HeadingAnchor: "global-parameters", Text: "| MaxTxSize | 8 MiB |", Score: 0.02},
		{ID: uuid.New(), DocumentID: v12, Path: "parameters_v12.md", HeadingTrail: []string{"Parameters v12"}, HeadingAnchor: "global-parameters", Text: "| MaxTxSize | 8 MiB |", Score: 0.02},
	}
	got := PromoteIdentifierDocuments("MaxTxSize for app version 12", hits)
	if got[0].Path != "parameters_v12.md" {
		t.Fatalf("got %s", got[0].Path)
	}
}

func TestSelectDocumentsSpreadsFiles(t *testing.T) {
	t.Parallel()
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: a, Path: "a.md", Text: "a1"},
		{ID: uuid.New(), DocumentID: a, Path: "a.md", Text: "a2"},
		{ID: uuid.New(), DocumentID: a, Path: "a.md", Text: "a3"},
		{ID: uuid.New(), DocumentID: b, Path: "b.md", Text: "b1"},
		{ID: uuid.New(), DocumentID: c, Path: "c.md", Text: "c1"},
	}
	got := SelectDocuments(hits, 3, 2)
	if len(got) != 3 {
		t.Fatalf("len %d", len(got))
	}
	if got[0].Path != "a.md" || got[1].Path != "b.md" || got[2].Path != "c.md" {
		t.Fatalf("got %s %s %s", got[0].Path, got[1].Path, got[2].Path)
	}
}

func TestSelectDocumentsKeepsSecondHeadingOfTopDoc(t *testing.T) {
	t.Parallel()
	docs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: docs[0], Path: "a.md", HeadingAnchor: "messages", Text: "use --force after 100"},
		{ID: uuid.New(), DocumentID: docs[0], Path: "a.md", HeadingAnchor: "before-you-start", Text: "a rollback deeper than 100 heights needs --force"},
		{ID: uuid.New(), DocumentID: docs[1], Path: "b.md", HeadingAnchor: "other", Text: "b"},
		{ID: uuid.New(), DocumentID: docs[2], Path: "c.md", HeadingAnchor: "other", Text: "c"},
		{ID: uuid.New(), DocumentID: docs[3], Path: "d.md", HeadingAnchor: "other", Text: "d"},
		{ID: uuid.New(), DocumentID: docs[4], Path: "e.md", HeadingAnchor: "other", Text: "e"},
	}
	got := SelectDocuments(hits, 5, 2)
	if len(got) != 5 {
		t.Fatalf("len %d", len(got))
	}
	if got[0].HeadingAnchor != "messages" || got[4].HeadingAnchor != "before-you-start" {
		t.Fatalf("got %s ... %s", got[0].HeadingAnchor, got[4].HeadingAnchor)
	}
	seen := map[string]bool{}
	for _, h := range got {
		seen[h.Path] = true
	}
	if !seen["a.md"] || !seen["b.md"] || !seen["c.md"] || !seen["d.md"] {
		t.Fatalf("lost a top document: %+v", seen)
	}
}

func TestExpandQueryAddsHeadingTerms(t *testing.T) {
	t.Parallel()
	hits := []store.Chunk{
		{HeadingTrail: []string{"Namespace"}, HeadingAnchor: "abstract", Text: "each blob has one namespace id"},
		{HeadingTrail: []string{"Namespace"}, HeadingAnchor: "id", Text: "SHARE_SIZE is 512"},
	}
	got := ExpandQuery("which identifier selects a publisher subset", hits)
	if got == "which identifier selects a publisher subset" {
		t.Fatal("expected expansion")
	}
	if !containsTerm(got, "namespace") {
		t.Fatalf("got %s", got)
	}
}

func containsTerm(s, term string) bool {
	for _, f := range splitTerms(s) {
		if f == term {
			return true
		}
	}
	return false
}

func splitTerms(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ' ' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func TestExpandParentsKeepsHeadingSection(t *testing.T) {
	t.Parallel()
	hit := store.Chunk{HeadingAnchor: "before-you-start", HeadingTrail: []string{"Before you start"}, Text: "need --force after 100 heights"}
	sibs := []store.Chunk{
		hit,
		{HeadingAnchor: "before-you-start", Text: "confirm the halt first"},
		{HeadingAnchor: "messages", Text: "unrelated messages"},
	}
	got := headingSection(hit, sibs)
	if len(got) != 2 {
		t.Fatalf("section %d", len(got))
	}
}

func TestRRFWeightPrefersVector(t *testing.T) {
	t.Parallel()
	vecHit := store.Chunk{ID: uuid.MustParse("00000000-0000-0000-0000-000000000011"), Text: "namespace id", Source: "vector"}
	ftsHit := store.Chunk{ID: uuid.MustParse("00000000-0000-0000-0000-000000000012"), Text: "adr", Source: "fts"}
	fused := RRFWeighted(60, []WeightedList{
		{Weight: 1, Hits: []store.Chunk{vecHit}},
		{Weight: 0.75, Hits: []store.Chunk{ftsHit}},
	})
	if fused[0].ID != vecHit.ID {
		t.Fatalf("expected vector hit first, got %s", fused[0].Text)
	}
}
