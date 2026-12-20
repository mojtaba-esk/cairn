package chunk

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestMarkdownHeadingsAndLines(t *testing.T) {
	t.Parallel()
	src := []byte("# Payments\n\nIntro.\n\n## Failover\n\npromote the replica\n")
	chunks := Markdown(src, Options{MaxTokens: 64, Overlap: 0})
	if len(chunks) == 0 {
		t.Fatal("no chunks")
	}
	found := false
	for _, c := range chunks {
		if strings.Contains(c.Text, "promote the replica") {
			found = true
			if c.HeadingAnchor != "failover" {
				t.Fatalf("anchor %q trail %v", c.HeadingAnchor, c.HeadingTrail)
			}
			if c.StartLine < 1 || c.EndLine < c.StartLine {
				t.Fatalf("bad lines %d-%d", c.StartLine, c.EndLine)
			}
		}
	}
	if !found {
		t.Fatalf("missing failover text: %+v", chunks)
	}
}

func TestIndexTextIncludesHeadingAndPath(t *testing.T) {
	t.Parallel()
	got := IndexText("payments-api.md", []string{"Payments API", "Deploy"}, "Roll out with a 10% canary.")
	if !strings.Contains(got, "payments-api.md") || !strings.Contains(got, "Deploy") || !strings.Contains(got, "canary") {
		t.Fatalf("index text %q", got)
	}
}

func TestSlug(t *testing.T) {
	t.Parallel()
	if got := Slug("Fail over the DB!"); got != "fail-over-the-db" {
		t.Fatalf("slug %q", got)
	}
}

func TestChunkInvariants(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 40).Draw(t, "lines")
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(rapid.StringMatching(`[a-z ]{0,40}`).Draw(t, "line"))
			b.WriteByte('\n')
		}
		chunks := Text([]byte(b.String()), Options{MaxTokens: 16, Overlap: 2})
		prev := 0
		for _, c := range chunks {
			if c.StartLine < 1 || c.EndLine < c.StartLine {
				t.Fatalf("range %d-%d", c.StartLine, c.EndLine)
			}
			if c.TokenCount <= 0 {
				t.Fatal("token count")
			}
			if c.StartLine < prev {
				t.Fatalf("unordered")
			}
			prev = c.StartLine
		}
	})
}

func FuzzText(f *testing.F) {
	f.Add("hello\nworld")
	f.Fuzz(func(_ *testing.T, s string) {
		_ = Text([]byte(s), Options{MaxTokens: 32, Overlap: 4})
	})
}
