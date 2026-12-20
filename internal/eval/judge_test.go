package eval

import (
	"context"
	"os"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/provider"
)

func TestJudgeCaches(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s1, err := Judge(context.Background(), provider.FakeChat{}, dir, "q", "a", "ctx")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Judge(context.Background(), provider.FakeChat{}, dir, "q", "a", "ctx")
	if err != nil {
		t.Fatal(err)
	}
	if s1 != s2 {
		t.Fatalf("%+v vs %+v", s1, s2)
	}
	_ = writeJudgeCache(dir, "bad", JudgeScores{})
	if err := os.WriteFile(dir+"/broken.json", []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := readJudgeCache(dir, "broken"); ok {
		t.Fatal("bad cache")
	}
}
