// Package console is a stdlib interactive prompt over Cairn ingest, search, and ask.
package console

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/store"
)

// Session is one console run.
type Session struct {
	App     *app.App
	In      io.Reader
	Out     io.Writer
	Debug   bool
	history []generate.Turn
}

const helpText = `Commands:
  <question>              ask the indexed corpus
  :search <query>         print retrieval hits
  :ingest <path|git-url>  ingest a directory or Git URL
  :sources                list ingested sources
  :debug on|off           print retrieved chunks after ask
  :new                    start a fresh chat with no history
  :help                   show this text
  :quit                   leave the console
`

// Run reads commands until EOF, :quit, or context cancel.
func (s *Session) Run(ctx context.Context) error {
	if s.In == nil {
		return fmt.Errorf("console input is required")
	}
	if s.Out == nil {
		return fmt.Errorf("console output is required")
	}
	if _, err := fmt.Fprintln(s.Out, "Cairn console. Type a question, or :help. One-shot CLI commands stay available as cairn ingest and cairn ask."); err != nil {
		return err
	}
	sc := bufio.NewScanner(s.In)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprint(s.Out, "cairn> "); err != nil {
			return err
		}
		if !sc.Scan() {
			_, _ = fmt.Fprintln(s.Out)
			return sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		done, err := s.handle(ctx, line)
		if err != nil {
			if _, werr := fmt.Fprintf(s.Out, "error: %v\n", err); werr != nil {
				return werr
			}
			continue
		}
		if done {
			return nil
		}
	}
}

func (s *Session) handle(ctx context.Context, line string) (bool, error) {
	if !strings.HasPrefix(line, ":") {
		return false, s.ask(ctx, line)
	}
	cmd, arg, _ := strings.Cut(line, " ")
	arg = strings.TrimSpace(arg)
	switch strings.ToLower(cmd) {
	case ":help", ":h", ":?":
		_, err := fmt.Fprint(s.Out, helpText)
		return false, err
	case ":quit", ":exit", ":q":
		return true, nil
	case ":sources":
		return false, s.sources(ctx)
	case ":ingest":
		if arg == "" {
			return false, fmt.Errorf("usage: :ingest <path|git-url>")
		}
		return false, s.ingest(ctx, arg)
	case ":search":
		if arg == "" {
			return false, fmt.Errorf("usage: :search <query>")
		}
		return false, s.search(ctx, arg)
	case ":new", ":clear":
		s.history = nil
		_, err := fmt.Fprintln(s.Out, "started a new chat")
		return false, err
	case ":debug":
		switch strings.ToLower(arg) {
		case "", "on", "true", "1":
			s.Debug = true
		case "off", "false", "0":
			s.Debug = false
		default:
			return false, fmt.Errorf("usage: :debug on|off")
		}
		_, err := fmt.Fprintf(s.Out, "debug=%v\n", s.Debug)
		return false, err
	default:
		return false, fmt.Errorf("unknown command %s; type :help", cmd)
	}
}

func (s *Session) ask(ctx context.Context, question string) error {
	hits, abstained, tokens, err := s.App.AskStreamHistory(ctx, question, s.history)
	if err != nil {
		return err
	}
	if abstained {
		if _, err := fmt.Fprintln(s.Out, generate.AbstainMessage); err != nil {
			return err
		}
		s.remember(question, generate.AbstainMessage)
		return s.printHits(hits)
	}
	var text strings.Builder
	for tok := range tokens {
		if tok.Err != nil {
			return tok.Err
		}
		if tok.Text != "" {
			text.WriteString(tok.Text)
			if _, err := fmt.Fprint(s.Out, tok.Text); err != nil {
				return err
			}
		}
	}
	if _, err := fmt.Fprintln(s.Out); err != nil {
		return err
	}
	parsed := generate.ParseCitations(text.String(), hits)
	if generate.ModelUnknown(parsed.Answer) {
		s.remember(question, generate.AbstainMessage)
		return s.printHits(hits)
	}
	for _, c := range parsed.Citations {
		if _, err := fmt.Fprintf(s.Out, "  [%d] %s lines %d-%d\n", c.N, c.Path, c.Lines[0], c.Lines[1]); err != nil {
			return err
		}
	}
	s.remember(question, parsed.Answer)
	return s.printHits(hits)
}

func (s *Session) remember(question, answer string) {
	s.history = append(s.history, generate.Turn{Role: "user", Content: question}, generate.Turn{Role: "assistant", Content: answer})
	if hist, err := generate.NormalizeHistory(s.history); err == nil {
		s.history = hist
	}
}

func (s *Session) search(ctx context.Context, query string) error {
	hits, err := s.App.Search(ctx, query)
	if err != nil {
		return err
	}
	if len(hits) == 0 {
		_, err := fmt.Fprintln(s.Out, "no hits")
		return err
	}
	for i, h := range hits {
		if _, err := fmt.Fprintf(s.Out, "%d. %s lines %d-%d score=%.4f\n", i+1, h.Path, h.StartLine, h.EndLine, h.Score); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) sources(ctx context.Context) error {
	srcs, err := s.App.Store.ListSources(ctx)
	if err != nil {
		return err
	}
	if len(srcs) == 0 {
		_, err := fmt.Fprintln(s.Out, "no sources")
		return err
	}
	for _, src := range srcs {
		if _, err := fmt.Fprintf(s.Out, "%s  %s  %s\n", src.ID, src.Kind, src.URI); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) ingest(ctx context.Context, target string) error {
	s.App.Ingest.Actor = "console"
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		res, err := s.App.Ingest.IngestGit(ctx, target)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(s.Out, "indexed=%d skipped=%d failed=%d deleted=%d ignored=%d binary=%d\n", res.Indexed, res.Skipped, res.Failed, res.Deleted, res.Ignored, res.Binary)
		return err
	}
	res, err := s.App.IngestPath(ctx, target)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.Out, "indexed=%d skipped=%d failed=%d deleted=%d ignored=%d binary=%d\n", res.Indexed, res.Skipped, res.Failed, res.Deleted, res.Ignored, res.Binary)
	return err
}

func (s *Session) printHits(hits []store.Chunk) error {
	if !s.Debug {
		return nil
	}
	for i, h := range hits {
		if _, err := fmt.Fprintf(s.Out, "hit %d %s lines %d-%d score=%.4f\n%s\n", i+1, h.Path, h.StartLine, h.EndLine, h.Score, h.Text); err != nil {
			return err
		}
	}
	return nil
}
