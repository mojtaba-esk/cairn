package chunk

import (
	"strings"
	"testing"
)

func TestGoChunksByDeclaration(t *testing.T) {
	t.Parallel()
	src := []byte(`package payments

// Promote promotes the replica.
func Promote() string {
	return "pg_promote"
}

type Config struct {
	DSN string
}
`)
	chunks, err := Go("promote.go", src, Options{MaxTokens: 128})
	if err != nil {
		t.Fatal(err)
	}
	var foundFunc, foundType bool
	for _, c := range chunks {
		if strings.Contains(c.Text, "pg_promote") {
			foundFunc = true
			if c.HeadingAnchor != "promote" {
				t.Fatalf("anchor %q trail %v", c.HeadingAnchor, c.HeadingTrail)
			}
			if !strings.Contains(c.Text, "Promote promotes") {
				t.Fatalf("missing doc comment: %s", c.Text)
			}
			if c.StartLine < 3 {
				t.Fatalf("start line %d", c.StartLine)
			}
		}
		if strings.Contains(c.Text, "DSN") {
			foundType = true
		}
	}
	if !foundFunc || !foundType {
		t.Fatalf("chunks %+v", chunks)
	}
}

func TestGoParseErrorFallsBackToText(t *testing.T) {
	t.Parallel()
	chunks, err := Go("bad.go", []byte("this is not go"), Options{MaxTokens: 32})
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected fallback chunks")
	}
}

func TestYAMLTopLevelKeys(t *testing.T) {
	t.Parallel()
	src := []byte("database:\n  host: db\nserver:\n  addr: ':8080'\n")
	chunks, err := Structured("cairn.yaml", src, Options{MaxTokens: 64})
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("got %d chunks: %+v", len(chunks), chunks)
	}
}

func TestJSONTopLevelKeys(t *testing.T) {
	t.Parallel()
	src := []byte(`{"alpha":{"n":1},"beta":[1,2]}`)
	chunks, err := Structured("doc.json", src, Options{MaxTokens: 64})
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("%+v", chunks)
	}
}

func TestOpenAPIByOperation(t *testing.T) {
	t.Parallel()
	src := []byte(`openapi: 3.1.0
paths:
  /health:
    get:
      summary: health
  /ask:
    post:
      summary: ask
`)
	chunks, err := Structured("openapi.yaml", src, Options{MaxTokens: 128})
	if err != nil {
		t.Fatal(err)
	}
	var get, post bool
	for _, c := range chunks {
		joined := strings.Join(c.HeadingTrail, " ")
		if strings.Contains(joined, "GET /health") {
			get = true
		}
		if strings.Contains(joined, "POST /ask") {
			post = true
		}
	}
	if !get || !post {
		t.Fatalf("%+v", chunks)
	}
}

func TestTOMLTables(t *testing.T) {
	t.Parallel()
	src := []byte("title = \"cairn\"\n\n[database]\nurl = \"postgres\"\n")
	chunks := TOML(src, Options{MaxTokens: 64})
	if len(chunks) < 2 {
		t.Fatalf("%+v", chunks)
	}
}

func TestMarkdownTableStaysTogether(t *testing.T) {
	t.Parallel()
	src := []byte("# T\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n")
	chunks := Markdown(src, Options{MaxTokens: 8, Overlap: 0})
	joined := ""
	for _, c := range chunks {
		if strings.Contains(c.Text, "| 1 | 2 |") {
			joined = c.Text
		}
	}
	if !strings.Contains(joined, "| 3 | 4 |") {
		t.Fatalf("table split across chunks: %+v", chunks)
	}
}

func TestRSTAndAsciiDocHeadings(t *testing.T) {
	t.Parallel()
	rst := RST([]byte("Failover\n========\n\npromote\n"), Options{MaxTokens: 64})
	if len(rst) == 0 || rst[len(rst)-1].HeadingAnchor != "failover" {
		t.Fatalf("rst %+v", rst)
	}
	ad := AsciiDoc([]byte("== Restore\n\nwal archive\n"), Options{MaxTokens: 64})
	if len(ad) == 0 || ad[0].HeadingAnchor != "restore" {
		t.Fatalf("adoc %+v", ad)
	}
}

func TestIsBinary(t *testing.T) {
	t.Parallel()
	if IsBinary([]byte("hello")) {
		t.Fatal("text")
	}
	if !IsBinary([]byte{'a', 0, 'b'}) {
		t.Fatal("nul")
	}
}

func TestSplitGoExtension(t *testing.T) {
	t.Parallel()
	chunks, err := Split("x.go", []byte("package x\nfunc F() {}\n"), Options{MaxTokens: 32})
	if err != nil || len(chunks) == 0 {
		t.Fatalf("%v %+v", err, chunks)
	}
}
