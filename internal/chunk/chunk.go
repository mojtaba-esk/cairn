// Package chunk splits documents into citation-ready chunks.
package chunk

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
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
const IndexVersion = "7"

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
		if cs, ok := c.(*ast.CodeSpan); ok {
			b.WriteString(cs.Value.Str(src))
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

type packedLine struct {
	text string
	line int
}

func packLines(lines []string, trail []string, anchor string, startLine int, page *int, opt Options) []Chunk {
	if len(lines) == 0 {
		return nil
	}
	maxTok := opt.maxTokens()
	overlap := opt.Overlap
	counter := opt.counter()
	exploded := explodeLongLines(lines, maxTok, counter)
	var out []Chunk
	i := 0
	for i < len(exploded) {
		var b strings.Builder
		j := i
		tokens := 0
		for j < len(exploded) {
			line := exploded[j].text
			add := counter.Count(line + "\n")
			inTable := isTableLine(line) || (j > i && isTableLine(exploded[j-1].text))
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
				StartLine:     startLine + exploded[i].line,
				EndLine:       startLine + exploded[j-1].line,
				Page:          pageCopy,
				TokenCount:    counter.Count(text),
			})
		}
		if j >= len(exploded) {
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

func explodeLongLines(lines []string, maxTok int, counter token.Counter) []packedLine {
	out := make([]packedLine, 0, len(lines))
	for i, line := range lines {
		for _, piece := range splitLongLine(line, maxTok, counter) {
			out = append(out, packedLine{text: piece, line: i})
		}
	}
	return out
}

func splitLongLine(line string, maxTok int, counter token.Counter) []string {
	if maxTok <= 0 {
		maxTok = 256
	}
	if counter.Count(line+"\n") <= maxTok {
		return []string{line}
	}
	runes := []rune(line)
	width := maxTok * 4
	if width < 1 {
		width = 1
	}
	parts := make([]string, 0, (len(runes)/width)+1)
	for i := 0; i < len(runes); i += width {
		end := i + width
		if end > len(runes) {
			end = len(runes)
		}
		parts = append(parts, string(runes[i:end]))
	}
	if len(parts) == 0 {
		return []string{line}
	}
	return parts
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

// IndexText is the searchable form of a chunk: path, heading trail, body, and
// identifiers extracted from that same chunk.
func IndexText(path string, heading []string, text string) string {
	return indexText(path, heading, text, SectionAliases(path, heading, []string{text}))
}

// IndexDocument builds searchable text for every chunk in a document.
// Each chunk keeps identifiers from its own body. The first chunk of a heading
// also carries section aliases so a query for a table parameter can still
// retrieve that section. Copying those aliases onto every row made FTS ranks
// identical and hid the asked row.
func IndexDocument(path string, headings [][]string, anchors []string, texts []string) []string {
	n := len(texts)
	out := make([]string, n)
	groups := map[string][]int{}
	order := make([]string, 0)
	for i := 0; i < n; i++ {
		key := headingKey(headingAt(headings, i), anchorAt(anchors, i))
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], i)
	}
	sectionAliases := map[string]string{}
	first := map[string]int{}
	for _, key := range order {
		idxs := groups[key]
		first[key] = idxs[0]
		var section []string
		var heading []string
		for _, i := range idxs {
			section = append(section, texts[i])
			if len(heading) == 0 {
				heading = headingAt(headings, i)
			}
		}
		sectionAliases[key] = SectionAliases(path, heading, section)
	}
	for i := 0; i < n; i++ {
		key := headingKey(headingAt(headings, i), anchorAt(anchors, i))
		aliases := SectionAliases(path, headingAt(headings, i), []string{texts[i]})
		if first[key] == i && sectionAliases[key] != "" {
			aliases = sectionAliases[key]
		}
		out[i] = indexText(path, headingAt(headings, i), texts[i], aliases)
	}
	return out
}

func indexText(path string, heading []string, text, aliases string) string {
	parts := make([]string, 0, 4+len(heading))
	if path != "" {
		parts = append(parts, path)
	}
	parts = append(parts, heading...)
	if text != "" {
		parts = append(parts, text)
	}
	if split := splitDottedIdentifiers(text); split != "" {
		parts = append(parts, split)
	}
	if aliases != "" {
		parts = append(parts, aliases)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func splitDottedIdentifiers(text string) string {
	seen := map[string]struct{}{}
	var parts []string
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.'
	}) {
		if !strings.Contains(tok, ".") {
			continue
		}
		for _, part := range strings.Split(tok, ".") {
			part = strings.TrimSpace(part)
			if len(part) < 2 {
				continue
			}
			key := strings.ToLower(part)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " ")
}

var (
	codeSpanRe = regexp.MustCompile("`([^`]+)`")
	boldRe     = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	fileRe     = regexp.MustCompile(`\b[A-Za-z0-9._-]+\.(?:sh|md|toml|ya?ml|json)\b`)
)

// SectionAliases returns a short identifier line extracted from a heading
// section: code spans, bold terms, filenames, and tokens with digits or underscores.
func SectionAliases(path string, heading []string, texts []string) string {
	seen := map[string]struct{}{}
	var terms []string
	add := func(term string) {
		term = strings.TrimSpace(term)
		term = strings.Trim(term, ".,;:()[]{}\"'")
		if term == "" {
			return
		}
		if len(term) > 64 || hexDigest(term) {
			return
		}
		key := strings.ToLower(term)
		if _, ok := seen[key]; ok {
			return
		}
		if len(key) < 2 {
			return
		}
		seen[key] = struct{}{}
		terms = append(terms, term)
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		part = strings.TrimSuffix(part, filepath.Ext(part))
		if part != "" && part != "." {
			add(part)
		}
	}
	for _, h := range heading {
		for _, tok := range strings.Fields(h) {
			add(tok)
		}
	}
	joined := strings.Join(texts, "\n")
	for _, m := range codeSpanRe.FindAllStringSubmatch(joined, -1) {
		add(m[1])
	}
	for _, m := range boldRe.FindAllStringSubmatch(joined, -1) {
		add(m[1])
	}
	for _, m := range fileRe.FindAllString(joined, -1) {
		add(m)
	}
	for _, tok := range strings.FieldsFunc(joined, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' && r != '.'
	}) {
		if identifierTerm(tok) {
			add(tok)
			if strings.Contains(tok, ".") {
				for _, part := range strings.Split(tok, ".") {
					add(part)
				}
			}
		}
	}
	if len(terms) == 0 {
		return ""
	}
	sort.Slice(terms, func(i, j int) bool {
		pi, pj := aliasPriority(terms[i]), aliasPriority(terms[j])
		if pi != pj {
			return pi > pj
		}
		return strings.ToLower(terms[i]) < strings.ToLower(terms[j])
	})
	if len(terms) > 48 {
		terms = terms[:48]
	}
	line := "aliases: " + strings.Join(terms, " ")
	if len(line) > 512 {
		line = line[:512]
		if i := strings.LastIndexByte(line, ' '); i > 0 {
			line = line[:i]
		}
	}
	return line
}

func hexDigest(term string) bool {
	if len(term) < 32 {
		return false
	}
	for _, r := range term {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func identifierTerm(term string) bool {
	if strings.ContainsAny(term, "0123456789_.") {
		return true
	}
	runes := []rune(term)
	letters, upper := 0, 0
	camel := false
	for i, r := range runes {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			letters++
		}
		if r >= 'A' && r <= 'Z' {
			upper++
			if i > 0 {
				camel = true
			}
		}
	}
	return camel || (letters >= 2 && upper == letters)
}

func aliasPriority(term string) int {
	if identifierTerm(term) {
		return 2
	}
	if len(term) >= 8 {
		return 1
	}
	return 0
}

func headingKey(heading []string, anchor string) string {
	if anchor != "" {
		return anchor
	}
	return strings.Join(heading, "\x00")
}

func headingAt(headings [][]string, i int) []string {
	if i < len(headings) {
		return headings[i]
	}
	return nil
}

func anchorAt(anchors []string, i int) string {
	if i < len(anchors) {
		return anchors[i]
	}
	return ""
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
