package chunk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Go chunks a Go file by declaration, keeping doc comments and line ranges.
func Go(path string, content []byte, opt Options) ([]Chunk, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, content, parser.ParseComments)
	if err != nil {
		return Text(content, opt), nil
	}
	pkg := file.Name.Name
	base := filepath.Base(path)
	var out []Chunk
	emit := func(name string, start, end token.Pos, text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		sp := fset.Position(start)
		ep := fset.Position(end)
		if ep.Line < sp.Line {
			ep.Line = sp.Line
		}
		trail := []string{pkg, base, name}
		chunks := packLines(splitLines(text), trail, Slug(name), sp.Line, nil, opt)
		for i := range chunks {
			if chunks[i].EndLine > ep.Line {
				chunks[i].EndLine = ep.Line
			}
		}
		out = append(out, chunks...)
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = recvName(d.Recv.List[0].Type) + "." + name
			}
			start := d.Pos()
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
			emit(name, start, d.End(), slicePos(fset, content, start, d.End()))
		case *ast.GenDecl:
			start := d.Pos()
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
			name := d.Tok.String()
			if len(d.Specs) > 0 {
				switch s := d.Specs[0].(type) {
				case *ast.TypeSpec:
					name = s.Name.Name
				case *ast.ValueSpec:
					if len(s.Names) > 0 {
						name = s.Names[0].Name
					}
				}
			}
			emit(name, start, d.End(), slicePos(fset, content, start, d.End()))
		}
	}
	if len(out) == 0 {
		return Text(content, opt), nil
	}
	return out, nil
}

func recvName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	default:
		return "recv"
	}
}

func slicePos(fset *token.FileSet, content []byte, start, end token.Pos) string {
	s := fset.Position(start).Offset
	e := fset.Position(end).Offset
	if s < 0 {
		s = 0
	}
	if e > len(content) {
		e = len(content)
	}
	if s > e {
		return ""
	}
	return string(content[s:e])
}

// Structured chunks YAML or JSON by top-level keys, or OpenAPI by operation.
func Structured(path string, content []byte, opt Options) ([]Chunk, error) {
	var root any
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".json" {
		if err := json.Unmarshal(content, &root); err != nil {
			return Text(content, opt), nil
		}
	} else {
		if err := yaml.Load(content, &root); err != nil {
			return Text(content, opt), nil
		}
	}
	m, ok := asStringMap(root)
	if !ok {
		return Text(content, opt), nil
	}
	if _, hasOpenAPI := m["openapi"]; hasOpenAPI || m["swagger"] != nil {
		if chunks := openAPIChunks(content, m, opt); len(chunks) > 0 {
			return chunks, nil
		}
	}
	return topLevelChunks(content, m, opt), nil
}

func asStringMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[fmt.Sprint(k)] = val
		}
		return out, true
	default:
		return nil, false
	}
}

func topLevelChunks(content []byte, m map[string]any, opt Options) []Chunk {
	lines := splitLines(string(content))
	var out []Chunk
	for key, val := range m {
		text := dumpValue(key, val)
		start := findKeyLine(lines, key)
		chunks := packLines(splitLines(text), []string{key}, Slug(key), start, nil, opt)
		out = append(out, chunks...)
	}
	if len(out) == 0 {
		return Text(content, opt)
	}
	return out
}

func openAPIChunks(content []byte, m map[string]any, opt Options) []Chunk {
	paths, ok := asStringMap(m["paths"])
	if !ok {
		return nil
	}
	lines := splitLines(string(content))
	var out []Chunk
	for p, raw := range paths {
		ops, ok := asStringMap(raw)
		if !ok {
			continue
		}
		for method, spec := range ops {
			method = strings.ToLower(method)
			switch method {
			case "get", "put", "post", "delete", "patch", "head", "options", "trace":
			default:
				continue
			}
			name := strings.ToUpper(method) + " " + p
			text := dumpValue(name, spec)
			start := findKeyLine(lines, strings.TrimSpace(p))
			out = append(out, packLines(splitLines(text), []string{"openapi", name}, Slug(name), start, nil, opt)...)
		}
	}
	return out
}

func dumpValue(key string, val any) string {
	b, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return key
	}
	return key + ":\n" + string(b)
}

func findKeyLine(lines []string, key string) int {
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, key+":") || trim == key+":" || strings.Contains(trim, `"`+key+`"`) {
			return i + 1
		}
	}
	return 1
}

// TOML chunks by top-level keys and tables.
func TOML(content []byte, opt Options) []Chunk {
	lines := splitLines(string(content))
	if len(lines) == 0 {
		return nil
	}
	type block struct {
		name  string
		start int
		end   int
	}
	var blocks []block
	cur := block{name: "toml", start: 1}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") && strings.Contains(trim, "]") {
			if i+1 > cur.start {
				cur.end = i
				blocks = append(blocks, cur)
			}
			name := strings.Trim(trim, "[]")
			cur = block{name: name, start: i + 1}
		}
	}
	cur.end = len(lines)
	blocks = append(blocks, cur)
	var out []Chunk
	for _, b := range blocks {
		if b.start < 1 {
			b.start = 1
		}
		section := lines[b.start-1 : b.end]
		out = append(out, packLines(section, []string{b.name}, Slug(b.name), b.start, nil, opt)...)
	}
	if len(out) == 0 {
		return Text(content, opt)
	}
	return out
}

// RST chunks reStructuredText by underline headings.
func RST(content []byte, opt Options) []Chunk {
	return headingUnderline(content, opt, isRSTUnderline)
}

// AsciiDoc chunks AsciiDoc by = heading markers.
func AsciiDoc(content []byte, opt Options) []Chunk {
	lines := splitLines(string(content))
	var marks []struct {
		line  int
		title string
	}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "=") {
			level := 0
			for level < len(trim) && trim[level] == '=' {
				level++
			}
			if level > 0 && level < len(trim) && trim[level] == ' ' {
				marks = append(marks, struct {
					line  int
					title string
				}{i + 1, strings.TrimSpace(trim[level:])})
			}
		}
	}
	return splitByMarks(lines, marks, opt)
}

func headingUnderline(content []byte, opt Options, isUnder func(string) bool) []Chunk {
	lines := splitLines(string(content))
	var marks []struct {
		line  int
		title string
	}
	for i := 0; i+1 < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if isUnder(lines[i+1]) && len(strings.TrimSpace(lines[i+1])) >= len(strings.TrimSpace(lines[i])) {
			marks = append(marks, struct {
				line  int
				title string
			}{i + 1, strings.TrimSpace(lines[i])})
		}
	}
	return splitByMarks(lines, marks, opt)
}

func isRSTUnderline(line string) bool {
	s := strings.TrimSpace(line)
	if len(s) < 2 {
		return false
	}
	c := s[0]
	if !strings.ContainsRune("=-~^\"'+#*", rune(c)) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return true
}

func splitByMarks(lines []string, marks []struct {
	line  int
	title string
}, opt Options) []Chunk {
	if len(marks) == 0 {
		return packLines(lines, nil, "", 1, nil, opt)
	}
	var out []Chunk
	if marks[0].line > 1 {
		out = append(out, packLines(lines[:marks[0].line-1], nil, "", 1, nil, opt)...)
	}
	for i, m := range marks {
		end := len(lines)
		if i+1 < len(marks) {
			end = marks[i+1].line - 1
		}
		section := lines[m.line-1 : end]
		out = append(out, packLines(section, []string{m.title}, Slug(m.title), m.line, nil, opt)...)
	}
	return out
}

// IsBinary reports NUL bytes or a high fraction of non-text bytes.
func IsBinary(content []byte) bool {
	if len(content) == 0 {
		return false
	}
	n := len(content)
	if n > 8000 {
		n = 8000
	}
	if bytes.IndexByte(content[:n], 0) >= 0 {
		return true
	}
	return false
}
