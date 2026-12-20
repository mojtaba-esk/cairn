// Package token counts tokens for chunking and context packing.
//
// The default counter is a documented approximation: Unicode rune count
// divided by 4, with a minimum of 1 for non-empty text. It is not a
// model-accurate tokenizer. See docs/adr/0009-token-counting.md.
package token

import "unicode/utf8"

// Counter estimates token counts.
type Counter interface {
	Count(text string) int
}

// Approx is the default rune/4 counter.
type Approx struct{}

// Count implements Counter.
func (Approx) Count(text string) int {
	if text == "" {
		return 0
	}
	n := utf8.RuneCountInString(text)
	c := n / 4
	if c < 1 {
		return 1
	}
	return c
}

// Default is the process-wide default counter.
var Default Counter = Approx{}
