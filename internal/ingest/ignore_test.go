package ingest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGitignoreMatcher(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("secret.md\nskip/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := loadIgnore(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil {
		t.Fatal("expected matcher")
	}
	if !m.Match([]string{"secret.md"}, false) {
		t.Fatal("secret.md")
	}
	if !m.Match([]string{"skip"}, true) {
		t.Fatal("skip dir")
	}
	if m.Match([]string{"keep.md"}, false) {
		t.Fatal("keep.md")
	}
	off, err := loadIgnore(dir, false)
	if err != nil || off != nil {
		t.Fatalf("disabled matcher %v %v", off, err)
	}
}
