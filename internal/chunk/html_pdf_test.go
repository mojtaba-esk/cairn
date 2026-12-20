package chunk

import (
	"strings"
	"testing"
)

func TestHTMLSkipsScript(t *testing.T) {
	t.Parallel()
	chunks, err := HTML([]byte(`<html><script>secret()</script><p>statusctl publish</p></html>`), Options{MaxTokens: 32})
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, c := range chunks {
		joined += c.Text
	}
	if strings.Contains(joined, "secret") {
		t.Fatal("script leaked")
	}
	if !strings.Contains(joined, "statusctl publish") {
		t.Fatalf("missing text: %q", joined)
	}
}

func TestPDFRejectsGarbage(t *testing.T) {
	t.Parallel()
	if _, err := PDF([]byte("not a pdf"), Options{}); err == nil {
		t.Fatal("expected error")
	}
}
