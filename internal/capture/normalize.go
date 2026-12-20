package capture

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	reUUID = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	reIP   = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	reTS   = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b`)
	reHex  = regexp.MustCompile(`\b[0-9a-fA-F]{16,}\b`)
	reNum  = regexp.MustCompile(`\b\d{5,}\b`)
)

// Line is one captured log line.
type Line struct {
	Time    time.Time
	Source  string
	Raw     string
	Message string
}

// Signature groups equivalent error lines.
type Signature struct {
	Key      string
	Count    int
	First    time.Time
	Last     time.Time
	Examples []string
}

// MaskIDs replaces volatile identifiers so repeated errors collapse.
func MaskIDs(s string) string {
	s = reUUID.ReplaceAllString(s, "<uuid>")
	s = reTS.ReplaceAllString(s, "<ts>")
	s = reIP.ReplaceAllString(s, "<ip>")
	s = reHex.ReplaceAllString(s, "<hex>")
	s = reNum.ReplaceAllString(s, "<n>")
	return s
}

// SignatureKey is the grouping key for a log line.
func SignatureKey(msg string) string {
	s := strings.ToLower(strings.TrimSpace(MaskIDs(msg)))
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "empty"
	}
	if len(s) > 240 {
		s = s[:240]
	}
	return s
}

// GroupSignatures collapses lines into counted signatures with a few examples.
func GroupSignatures(lines []Line, exampleCap int) []Signature {
	if exampleCap <= 0 {
		exampleCap = 3
	}
	by := map[string]*Signature{}
	var order []string
	for _, ln := range lines {
		key := SignatureKey(ln.Message)
		sig, ok := by[key]
		if !ok {
			sig = &Signature{Key: key, First: ln.Time, Last: ln.Time}
			by[key] = sig
			order = append(order, key)
		}
		sig.Count++
		if !ln.Time.IsZero() {
			if sig.First.IsZero() || ln.Time.Before(sig.First) {
				sig.First = ln.Time
			}
			if ln.Time.After(sig.Last) {
				sig.Last = ln.Time
			}
		}
		if len(sig.Examples) < exampleCap {
			sig.Examples = append(sig.Examples, ln.Raw)
		}
	}
	out := make([]Signature, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Key < out[j].Key
		}
		return out[i].Count > out[j].Count
	})
	return out
}

// CollapseRepeats turns consecutive identical messages into one line with a count.
func CollapseRepeats(lines []Line) []Line {
	if len(lines) == 0 {
		return nil
	}
	var out []Line
	prev := lines[0]
	count := 1
	flush := func() {
		item := prev
		if count > 1 {
			item.Raw = prev.Raw + "  (repeated " + itoa(count) + " times)"
			item.Message = prev.Message
		}
		out = append(out, item)
	}
	for _, ln := range lines[1:] {
		if ln.Message == prev.Message && ln.Source == prev.Source {
			count++
			continue
		}
		flush()
		prev = ln
		count = 1
	}
	flush()
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
