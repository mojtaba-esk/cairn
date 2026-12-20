package generate

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func TestBuildPromptAndCoverage(t *testing.T) {
	t.Parallel()
	hits := []store.Chunk{{ID: uuid.New(), Path: "a.md", Text: "promote the replica", HeadingTrail: []string{"Failover"}, StartLine: 1, EndLine: 2, Score: 0.03}}
	sys, user := BuildPrompt("fail over payments", hits)
	if !strings.Contains(sys, "Cairn") || !strings.Contains(user, "<<<SOURCE 1") {
		t.Fatalf("prompt %q %q", sys, user)
	}
	if Coverage("promote replica", hits) < 0.5 {
		t.Fatal("coverage")
	}
}
