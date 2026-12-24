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

func TestOpenCodeDoctorRequiresKey(t *testing.T) {
	t.Parallel()
	checks := checkProvider(t.Context(), "chat", config.ProviderConfig{Provider: "opencode"})
	if len(checks) != 1 || checks[0].OK || !strings.Contains(checks[0].Detail, "api key missing") {
		t.Fatalf("%+v", checks)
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
