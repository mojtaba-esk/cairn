package usererr

import (
	"strings"
	"testing"
)

func TestCatalogHasCauseAndRemedy(t *testing.T) {
	t.Parallel()
	got := Catalog()
	if len(got) < 15 {
		t.Fatalf("want at least 15 modes, got %d", len(got))
	}
	for _, m := range got {
		if m.Cause == "" || m.Remedy == "" {
			t.Fatalf("incomplete %+v", m)
		}
		if !strings.Contains(m.Error(), "Fix:") {
			t.Fatalf("missing fix: %s", m.Error())
		}
	}
}
