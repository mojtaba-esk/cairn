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

func TestMarkdownCodeSpanHeadingAnchor(t *testing.T) {
	t.Parallel()
	src := []byte("# `x/blob`\n\nIntro.\n\n#### `GasPerBlobByte`\n\nCurrently, the default value is 8.\n")
	chunks := Markdown(src, Options{MaxTokens: 64, Overlap: 0})
	found := false
	for _, c := range chunks {
		if strings.Contains(c.Text, "default value is 8") {
			found = true
			if c.HeadingAnchor != "gasperblobbyte" {
				t.Fatalf("anchor %q trail %v", c.HeadingAnchor, c.HeadingTrail)
			}
		}
	}
	if !found {
		t.Fatalf("missing gas chunk: %+v", chunks)
	}
}

func TestSplitLongLineKeepsTokenBudget(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("abcd", 400) // 1600 runes, well above 16*4
	chunks := Text([]byte(line+"\n"), Options{MaxTokens: 16, Overlap: 0})
	if len(chunks) < 2 {
		t.Fatalf("expected oversized line to split, got %d chunks", len(chunks))
	}
	for _, c := range chunks {
		if c.TokenCount > 16 {
			t.Fatalf("chunk tokens %d text %q", c.TokenCount, c.Text)
		}
		if c.StartLine != 1 || c.EndLine != 1 {
			t.Fatalf("split pieces should keep the original line, got %d-%d", c.StartLine, c.EndLine)
		}
	}
}

func TestIndexTextIncludesHeadingAndPath(t *testing.T) {
	t.Parallel()
	got := IndexText("payments-api.md", []string{"Payments API", "Deploy"}, "Roll out with a 10% canary.")
	if !strings.Contains(got, "payments-api.md") || !strings.Contains(got, "Deploy") || !strings.Contains(got, "canary") {
		t.Fatalf("index text %q", got)
	}
}

func TestIndexDocumentSharesHeadingAliases(t *testing.T) {
	t.Parallel()
	got := IndexDocument("specs/src/consensus.md",
		[][]string{{"Constants"}, {"Constants"}, {"Constants"}},
		[]string{"constants", "constants", "constants"},
		[]string{"### Constants", "| MaxTxSize | 8 MiB |", "| `SHARE_SIZE` | `uint64` | `512` |"},
	)
	if len(got) != 3 {
		t.Fatalf("len %d", len(got))
	}
	if !strings.Contains(got[0], "SHARE_SIZE") || !strings.Contains(got[0], "MaxTxSize") {
		t.Fatalf("heading alias missing from first chunk: %q", got[0])
	}
	if strings.Contains(got[1], "SHARE_SIZE") {
		t.Fatalf("sibling alias leaked onto later row: %q", got[1])
	}
	if !strings.Contains(got[1], "MaxTxSize") {
		t.Fatalf("row lost its own identifier: %q", got[1])
	}
	dotted := IndexText("specs/src/parameters_v12.md", []string{"Module parameters"}, "| gov.MinDeposit | 10_000_000_000 utia |")
	if !strings.Contains(dotted, "MinDeposit") {
		t.Fatalf("dotted identifier was not split: %q", dotted)
	}
	if !strings.Contains(SectionAliases("docs/hardfork/rollback.md", []string{"Quick reference"}, []string{"bash recovery.sh rollback"}), "recovery.sh") {
		t.Fatal("filename alias")
	}
	long := SectionAliases("a.md", []string{"H"}, []string{"`" + strings.Repeat("x", 200) + "`"})
	if strings.Contains(long, strings.Repeat("x", 80)) {
		t.Fatalf("alias term too long: %q", long)
	}
	digest := "c8c2e621cd49eed333624025f154e8a44e3451fcb66286458838a006b61da5b3"
	aliases := SectionAliases("scripts/embedded_checksums.txt", nil, []string{digest + " v3.13.0/celestia-app_Linux_x86_64.tar.gz"})
	if strings.Contains(aliases, digest) {
		t.Fatalf("hex digest leaked into aliases: %q", aliases)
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
