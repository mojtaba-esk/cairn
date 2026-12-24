//go:build integration

package console_test

import (
	"bytes"
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/console"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestConsoleIngestAskAndAbstain(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	a, err := app.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	if err := a.Store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.EnsureDim(ctx, cfg.Embed.Dim); err != nil {
		t.Fatal(err)
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	in := strings.NewReader(":ingest " + filepath.Join(root, "examples/runbooks") + "\n" +
		":sources\n" +
		"How do I fail over the payments database?\n" +
		"What is the CEO home address?\n" +
		":quit\n")
	var out bytes.Buffer
	s := &console.Session{App: a, In: in, Out: &out}
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "indexed=") {
		t.Fatalf("ingest missing: %s", got)
	}
	if !strings.Contains(got, "examples/runbooks") && !strings.Contains(got, "dir") {
		t.Fatalf("sources missing: %s", got)
	}
	if !strings.Contains(strings.ToLower(got), "payments") {
		t.Fatalf("ask answer missing payments: %s", got)
	}
	if !strings.Contains(got, "I don't know based on the indexed sources.") {
		t.Fatalf("abstain missing: %s", got)
	}
}
