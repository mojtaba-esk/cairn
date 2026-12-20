package doctor

import (
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/config"
)

func TestFormatFailedIncludesFix(t *testing.T) {
	t.Parallel()
	out := Format(Report{Checks: []Check{{Name: "postgres", Detail: "connection refused", Fix: "start postgres"}}})
	if !strings.Contains(out, "FAIL postgres") || !strings.Contains(out, "fix: start postgres") {
		t.Fatalf("format: %s", out)
	}
}

func TestConfigCheck(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Embed.Dim = 0
	c := checkConfig(cfg)
	if c.OK {
		t.Fatal("expected invalid config")
	}
}
