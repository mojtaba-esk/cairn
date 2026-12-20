package capture

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const maxLineBytes = 16 << 10

// ParseLogs splits raw log text into lines. Overlong lines fail closed.
func ParseLogs(source, raw string) ([]Line, error) {
	if !utf8.ValidString(raw) {
		raw = strings.ToValidUTF8(raw, "\uFFFD")
	}
	sc := bufio.NewScanner(strings.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	var out []Line
	for sc.Scan() {
		text := sc.Text()
		if skipNoise(text) {
			continue
		}
		out = append(out, Line{
			Time:    parseTime(text),
			Source:  source,
			Raw:     text,
			Message: extractMessage(text),
		})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("parse logs from %s: %w", source, err)
	}
	return out, nil
}

// ParseLogsReader reads at most limit bytes from r.
func ParseLogsReader(source string, r io.Reader, limit int64) ([]Line, error) {
	if limit <= 0 {
		limit = 8 << 20
	}
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("log source %s exceeds %d byte capture limit; narrow the time window", source, limit)
	}
	return ParseLogs(source, string(b))
}

func parseTime(s string) time.Time {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return time.Time{}
	}
	candidates := make([]string, 0, len(fields)+1)
	for i, f := range fields {
		candidates = append(candidates, strings.Trim(f, "[]|"))
		if i+1 < len(fields) {
			candidates = append(candidates, strings.Trim(f, "[]|")+" "+strings.Trim(fields[i+1], "[]|"))
		}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, c := range candidates {
		c = strings.Trim(c, "[]")
		for _, layout := range layouts {
			if ts, err := time.Parse(layout, c); err == nil {
				return ts
			}
		}
	}
	return time.Time{}
}

func stripPrefix(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "|"); i >= 0 && i < 40 {
		rest := strings.TrimSpace(s[i+1:])
		if rest != "" {
			s = rest
		}
	}
	if i := strings.Index(s, " "); i > 0 && i < 40 {
		rest := strings.TrimSpace(s[i+1:])
		if rest != "" && parseTime(s[:i]) != (time.Time{}) {
			return rest
		}
	}
	return s
}

func extractMessage(s string) string {
	msg := stripPrefix(s)
	lower := strings.ToLower(msg)
	for _, key := range []string{"body:", "message:"} {
		if i := strings.Index(lower, key); i >= 0 {
			rest := strings.TrimSpace(msg[i+len(key):])
			rest = strings.Trim(rest, `",' `)
			if rest != "" {
				return rest
			}
		}
	}
	return msg
}

func skipNoise(s string) bool {
	msg := strings.TrimSpace(stripPrefix(s))
	switch msg {
	case "", "{", "}", "},", "],", "[", "]", "attributes: {", "resource: {", "err: {":
		return true
	}
	if strings.HasPrefix(msg, "'service.") || strings.HasPrefix(msg, "'process.") || strings.HasPrefix(msg, "'host.") || strings.HasPrefix(msg, "'os.") {
		return true
	}
	low := strings.ToLower(msg)
	for _, prefix := range []string{"traceid:", "spanid:", "traceflags:", "severitytext:", "severitynumber:", "eventname:", "timestamp:", "instrumentationscope:", "attributes:", "resource:"} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}
	if strings.Contains(low, "thread-stream/lib/worker.js") || strings.Contains(low, "auto-instrumentations-node") {
		return true
	}
	if strings.Contains(low, "lastfourdigits:") || strings.HasPrefix(strings.TrimSpace(low), "'--require'") || strings.Contains(low, "/nodejs/bin/node") {
		return true
	}
	return false
}
