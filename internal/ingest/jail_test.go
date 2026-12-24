package ingest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfineDirRejectsOutsideRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := ConfineDir(outside, []string{root}); err == nil {
		t.Fatal("expected outside path to be rejected")
	}
	got, err := ConfineDir(root, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("expected resolved root")
	}
}

func TestConfineFileRejectsSymlinkEscape(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "notes.md")
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfineFile(root, link); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}
