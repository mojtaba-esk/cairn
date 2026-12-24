package capture

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"pgregory.net/rapid"
)

func TestRedactPositiveAndNegative(t *testing.T) {
	t.Parallel()
	pos := []string{
		"Authorization: Bearer abcdefghijk",
		"api_key=supersecretvalue",
		"token sk-not-real but token=abcdefghijk",
		"-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----",
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.aaaaaaaaaaaa.bbbbbbbbbbbb",
		"postgres://cairn:s3cretpass@localhost:5432/cairn",
		"user@example.com",
		"AKIAIOSFODNN7EXAMPLE",
		"card 4111111111111111",
		"ghp_abcdefghijklmnopqrstuvwxyz1234",
		"Authorization: Basic dXNlcjpwYXNzd29yZA==",
	}
	for _, in := range pos {
		out, n := Redact(in)
		if n.Total() == 0 {
			t.Fatalf("expected redaction for %q -> %q", in, out)
		}
		if strings.Contains(out, "supersecretvalue") || strings.Contains(out, "s3cretpass") || strings.Contains(out, "user@example.com") || strings.Contains(out, "ghp_abcdefghijklmnopqrstuvwxyz1234") {
			t.Fatalf("secret leaked: %q", out)
		}
	}
	neg := []string{
		"promote the replica",
		"timeout is 4 seconds",
		"order 12345",
		"visit https://example.com/docs",
	}
	for _, in := range neg {
		out, n := Redact(in)
		if n.Total() != 0 {
			t.Fatalf("false positive on %q: %+v %q", in, n, out)
		}
	}
}

func TestGroupAndCollapse(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	lines := []Line{
		{Time: now, Source: "a", Raw: "error timeout id=11111", Message: "error timeout id=11111"},
		{Time: now.Add(time.Second), Source: "a", Raw: "error timeout id=11111", Message: "error timeout id=11111"},
		{Time: now.Add(2 * time.Second), Source: "a", Raw: "error timeout id=22222", Message: "error timeout id=22222"},
	}
	sigs := GroupSignatures(lines, 2)
	if len(sigs) != 1 || sigs[0].Count != 3 {
		t.Fatalf("sigs=%+v", sigs)
	}
	col := CollapseRepeats(lines)
	if len(col) != 2 {
		t.Fatalf("collapsed=%d", len(col))
	}
}

func TestBuildBudgetAndRedact(t *testing.T) {
	t.Parallel()
	lines, err := ParseLogs("app", "2026-12-20T12:00:00Z checkout timeout api_key=supersecretvalue\n")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Build(BuildOptions{
		Meta:     Meta{System: "demo", Symptom: "checkout timeouts", Tool: "cairn-test", CapturedAt: time.Now().UTC()},
		Lines:    lines,
		MaxBytes: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(snap.Markdown, "supersecretvalue") {
		t.Fatal("secret written to snapshot")
	}
	if snap.Bytes > 4096 {
		t.Fatalf("budget exceeded: %d", snap.Bytes)
	}
	if !strings.Contains(snap.Markdown, "checkout timeout") {
		t.Fatalf("missing excerpt: %s", snap.Markdown)
	}
}

func TestBuildPrefersErrorSignatures(t *testing.T) {
	t.Parallel()
	raw := "payment  | 2026-12-20T18:38:41.359951544Z   body: 'Charge request received.',\n" +
		"payment  | 2026-12-20T18:38:41.365154273Z   body: 'Payment request failed. Invalid token.',\n"
	lines, err := ParseLogs("compose", raw)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Build(BuildOptions{
		Meta:     Meta{System: "otel", Symptom: "checkout PAYMENT_FAILED", Tool: "t", CapturedAt: time.Now().UTC()},
		Lines:    lines,
		MaxBytes: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Markdown, "Payment request failed") {
		t.Fatalf("missing failure excerpt: %s", snap.Markdown)
	}
}

func TestBudgetProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 40).Draw(t, "n")
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString("error boom ")
			b.WriteString(rapid.StringMatching(`[a-z]{3,12}`).Draw(t, "w"))
			b.WriteByte('\n')
		}
		lines, err := ParseLogs("p", b.String())
		if err != nil {
			t.Fatal(err)
		}
		max := rapid.IntRange(800, 4000).Draw(t, "max")
		snap, err := Build(BuildOptions{Meta: Meta{System: "p", Tool: "t", CapturedAt: time.Now().UTC()}, Lines: lines, MaxBytes: max})
		if err != nil {
			if !strings.Contains(err.Error(), "limit") {
				t.Fatal(err)
			}
			return
		}
		if snap.Bytes > max {
			t.Fatalf("bytes %d > %d", snap.Bytes, max)
		}
		if !utf8.ValidString(snap.Markdown) {
			t.Fatal("invalid utf8")
		}
	})
}

func TestParseComposeJSONLogs(t *testing.T) {
	t.Parallel()
	raw := "payment  | 2026-12-20T18:38:05.964786900Z {\npayment  | 2026-12-20T18:38:05.964807980Z   resource: {\npayment  | 2026-12-20T18:38:06.000000000Z   body: 'Payment request failed. Invalid token. demo.user_context.loyalty_level=gold',\n"
	lines, err := ParseLogs("compose", raw)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ln := range lines {
		if strings.Contains(ln.Message, "Payment request failed") {
			found = true
			if ln.Time.IsZero() {
				t.Fatal("expected compose timestamp")
			}
		}
		if ln.Message == "{" || strings.HasPrefix(ln.Message, "resource:") {
			t.Fatalf("noise kept: %+v", ln)
		}
	}
	if !found {
		t.Fatalf("missing payment failure line: %+v", lines)
	}
}

func TestLooksSecretAfterPartialRedaction(t *testing.T) {
	t.Parallel()
	if !LooksSecret("token [REDACTED_TOKEN] leftover api_key=supersecretvalue99") {
		t.Fatal("expected leftover secret to be detected")
	}
}

func TestCollectLogFilesShareRawBudget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.log")
	b := filepath.Join(dir, "b.log")
	payload := strings.Repeat("error timeout\n", 200)
	if err := os.WriteFile(a, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := Collector{}.Collect(context.Background(), Request{
		LogFiles:    []string{a, b},
		MaxRawBytes: int64(len(payload) + 10),
		Since:       time.Now().Add(-time.Hour),
		Until:       time.Now(),
	})
	if err == nil {
		t.Fatal("expected combined log files to exceed the raw budget")
	}
}

func TestCollectLogFileAndLimits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	if err := os.WriteFile(path, []byte("2026-12-20T12:00:00Z fail\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := Collector{}
	lines, _, err := c.Collect(context.Background(), Request{
		Since:    time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC),
		Until:    time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC),
		LogFiles: []string{path},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 {
		t.Fatalf("lines=%d", len(lines))
	}
	_, _, err = c.Collect(context.Background(), Request{
		Since: time.Now().Add(-48 * time.Hour),
		Until: time.Now(),
	})
	if err == nil {
		t.Fatal("expected window error")
	}
}

func TestCollectComposeUsesRunner(t *testing.T) {
	c := Collector{Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "docker" {
			t.Fatalf("cmd %s", name)
		}
		return []byte("2026-12-20T12:00:00Z payments timeout\n"), nil
	}}
	lines, _, err := c.Collect(context.Background(), Request{
		Since:       time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC),
		Until:       time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC),
		ComposeFile: "deploy/docker-compose.yml",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0].Raw, "payments timeout") {
		t.Fatalf("%+v", lines)
	}
}

func FuzzRedact(f *testing.F) {
	f.Add("hello")
	f.Add("api_key=abcdefghijk")
	f.Fuzz(func(t *testing.T, s string) {
		out, _ := Redact(s)
		if !utf8.ValidString(s) {
			return
		}
		if strings.Contains(s, "api_key=abcdefghijk") && strings.Contains(out, "abcdefghijk") {
			t.Fatalf("leaked: %q", out)
		}
	})
}

func FuzzParseLogs(f *testing.F) {
	f.Add("2026-12-20T12:00:00Z boom\n")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseLogs("f", s)
	})
}

func FuzzMaskIDs(f *testing.F) {
	f.Add("error id=550e8400-e29b-41d4-a716-446655440000")
	f.Fuzz(func(t *testing.T, s string) {
		_ = MaskIDs(s)
		_ = SignatureKey(s)
	})
}

func FuzzBuildSnapshot(f *testing.F) {
	f.Add("payments timeout api_key=abcdefghijk")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = Build(BuildOptions{
			Meta:     Meta{System: "fuzz", Tool: "fuzz"},
			Lines:    []Line{{Raw: s, Message: s}},
			MaxBytes: 4096,
		})
	})
}
