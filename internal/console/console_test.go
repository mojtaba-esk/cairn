package console

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/generate"
)

func TestHelpAndQuitWithoutApp(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(":help\n:quit\n")
	var out bytes.Buffer
	s := &Session{In: in, Out: &out}
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, ":ingest") || !strings.Contains(got, "cairn>") {
		t.Fatalf("output %q", got)
	}
}

func TestNewChatClearsHistory(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(":new\n:help\n:quit\n")
	var out bytes.Buffer
	s := &Session{In: in, Out: &out, history: []generate.Turn{{Role: "user", Content: "prior"}}}
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(s.history) != 0 {
		t.Fatalf("history %#v", s.history)
	}
	if !strings.Contains(out.String(), "started a new chat") || !strings.Contains(out.String(), ":new") {
		t.Fatalf("output %q", out.String())
	}
}

func TestUnknownCommandAndDebugToggle(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(":nope\n:debug on\n:debug maybe\n:quit\n")
	var out bytes.Buffer
	s := &Session{In: in, Out: &out}
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "unknown command") {
		t.Fatalf("missing unknown command: %q", got)
	}
	if !strings.Contains(got, "debug=true") {
		t.Fatalf("debug did not turn on: %q", got)
	}
	if !strings.Contains(got, "usage: :debug on|off") {
		t.Fatalf("bad debug usage not reported: %q", got)
	}
}
