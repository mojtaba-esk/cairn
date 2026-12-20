// Package chunk splits documents into citation-ready chunks.
package chunk

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"golang.org/x/net/html"

	"github.com/ledongthuc/pdf"

	"github.com/mojtaba-esk/cairn/internal/token"
)

// IndexVersion is mixed into document hashes so indexing changes force re-ingest.
const IndexVersion = "3"

// Chunk is a heading-aware slice of a document.
type Chunk struct {
	Text          string
	HeadingTrail  []string
	HeadingAnchor string
	StartLine     int
	EndLine       int
	Page          *int
	TokenCount    int
}

// Options control chunk size.
type Options struct {
	MaxTokens int
	Overlap   int
	Counter   token.Counter
}

func (o Options) counter() token.Counter {
	if o.Counter != nil {
		return o.Counter
	}
	return token.Default
}

func (o Options) maxTokens() int {
	if o.MaxTokens <= 0 {
		return 256
	}
	return o.MaxTokens
}

// Split chooses a chunker from the file extension.
func Split(path string, content []byte, opt Options) ([]Chunk, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return Markdown(content, opt), nil
	case ".html", ".htm":
		return HTML(content, opt)
	case ".pdf":
		return PDF(content, opt)
	case ".go":
		return Go(path, content, opt)
	case ".yaml", ".yml", ".json":
		return Structured(path, content, opt)
	case ".toml":
		return TOML(content, opt), nil
	case ".rst":
		return RST(content, opt), nil
	case ".adoc", ".asciidoc":
		return AsciiDoc(content, opt), nil
	default:
		return Text(content, opt), nil
	}
}

// Text chunks plain text by token budget, tracking line numbers.
func Text(content []byte, opt Options) []Chunk {
	return packLines(splitLines(string(content)), nil, "", 1, nil, opt)
}

// Markdown chunks by heading sections using goldmark, then packs by token budget.
func Markdown(content []byte, opt Options) []Chunk {
	src := content
	p := parser.New(parser.WithExtensions(extension.NewGFMParser()))
	doc := p.Parse(src)
	type mark struct {
		line  int
		level int
		title string
	}
	var marks []mark
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		title := headingText(h, src)
		line := lineOf(src, h.Pos())
		if line < 1 {
			line = 1
		}
		marks = append(marks, mark{line: line, level: h.Level, title: title})
		return ast.WalkContinue, nil
	})
	lines := splitLines(string(src))
	if len(marks) == 0 {
		return packLines(lines, nil, "", 1, nil, opt)
	}
	var out []Chunk
	trail := make([]string, 0, 6)
	// Preamble before the first heading.
	if marks[0].line > 1 {
		out = append(out, packLines(lines[:marks[0].line-1], nil, "", 1, nil, opt)...)
	}
	for i, m := range marks {
		for len(trail) >= m.level {
			trail = trail[:len(trail)-1]
		}
		for len(trail) < m.level-1 {
			trail = append(trail, "")
		}
		trail = append(trail, m.title)
		start := m.line
		end := len(lines)
		if i+1 < len(marks) {
			end = marks[i+1].line - 1
		}
		if start < 1 {
			start = 1
		}
		if end > len(lines) {
			end = len(lines)
		}
		section := lines[start-1 : end]
		anchor := Slug(m.title)
		copied := append([]string(nil), trail...)
		out = append(out, packLines(section, copied, anchor, start, nil, opt)...)
	}
	return out
}

func headingText(n ast.Node, src []byte) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			b.WriteString(t.Value.Str(src))
			continue
		}
		b.WriteString(headingText(c, src))
	}
	return strings.TrimSpace(b.String())
}

// HTML extracts visible text then chunks it.
func HTML(content []byte, opt Options) ([]Chunk, error) {
	doc, err := html.Parse(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript":
				return
			case "p", "div", "br", "li", "h1", "h2", "h3", "h4", "tr":
				b.WriteByte('\n')
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return Text([]byte(b.String()), opt), nil
}

// PDF extracts text from text-based PDFs. Citations use page + extracted lines.
func PDF(content []byte, opt Options) ([]Chunk, error) {
	r, err := pdf.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("open pdf: %w", err)
	}
	var out []Chunk
	n := r.NumPage()
	if n == 0 {
		return nil, fmt.Errorf("pdf has no pages")
	}
	for i := 1; i <= n; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			return nil, fmt.Errorf("pdf page %d: %w", i, err)
		}
		page := i
		chunks := packLines(splitLines(text), []string{fmt.Sprintf("page %d", i)}, fmt.Sprintf("page-%d", i), 1, &page, opt)
		out = append(out, chunks...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pdf contained no extractable text")
	}
	return out, nil
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func packLines(lines []string, trail []string, anchor string, startLine int, page *int, opt Options) []Chunk {
	if len(lines) == 0 {
		return nil
	}
	maxTok := opt.maxTokens()
	overlap := opt.Overlap
	counter := opt.counter()
	var out []Chunk
	i := 0
	for i < len(lines) {
		var b strings.Builder
		j := i
		tokens := 0
		for j < len(lines) {
			line := lines[j]
			add := counter.Count(line + "\n")
			inTable := isTableLine(line) || (j > i && isTableLine(lines[j-1]))
			if tokens > 0 && tokens+add > maxTok && !inTable {
				break
			}
			if tokens > 0 && tokens+add > maxTok*2 {
				break
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(line)
			tokens += add
			j++
			if tokens >= maxTok && !isTableLine(line) {
				break
			}
		}
		text := strings.TrimSpace(b.String())
		if text != "" {
			pageCopy := page
			out = append(out, Chunk{
				Text:          text,
				HeadingTrail:  append([]string(nil), trail...),
				HeadingAnchor: anchor,
				StartLine:     startLine + i,
				EndLine:       startLine + j - 1,
				Page:          pageCopy,
				TokenCount:    counter.Count(text),
			})
		}
		if j >= len(lines) {
			break
		}
		next := j - overlap
		if next <= i {
			next = i + 1
		}
		i = next
	}
	return out
}

func isTableLine(line string) bool {
	s := strings.TrimSpace(line)
	return strings.HasPrefix(s, "|") && strings.HasSuffix(s, "|")
}

func lineOf(src []byte, pos int) int {
	if pos <= 0 {
		return 1
	}
	if pos > len(src) {
		pos = len(src)
	}
	return 1 + bytes.Count(src[:pos], []byte{'\n'})
}

// IndexText is the searchable form of a chunk: path, heading trail, and body.
func IndexText(path string, heading []string, text string) string {
	parts := make([]string, 0, 2+len(heading))
	if path != "" {
		parts = append(parts, path)
	}
	parts = append(parts, heading...)
	if text != "" {
		parts = append(parts, text)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// Slug returns a GitHub-style heading anchor.
func Slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
