package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
)

// CachedEmbedder memoizes vectors by model fingerprint and text.
type CachedEmbedder struct {
	Inner Embedder
	Max   int

	mu    sync.Mutex
	items map[string][]float32
	order []string
}

// NewCachedEmbedder wraps inner with an in-memory cache.
func NewCachedEmbedder(inner Embedder, max int) *CachedEmbedder {
	if max <= 0 {
		max = 4096
	}
	return &CachedEmbedder{Inner: inner, Max: max, items: map[string][]float32{}}
}

// Fingerprint implements Embedder.
func (c *CachedEmbedder) Fingerprint() string { return c.Inner.Fingerprint() }

// Embed implements Embedder.
func (c *CachedEmbedder) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	missingIdx := make([]int, 0, len(inputs))
	missing := make([]string, 0, len(inputs))
	fp := c.Fingerprint()
	c.mu.Lock()
	for i, in := range inputs {
		if vec, ok := c.items[cacheKey(fp, in)]; ok {
			out[i] = append([]float32(nil), vec...)
			continue
		}
		missingIdx = append(missingIdx, i)
		missing = append(missing, in)
	}
	c.mu.Unlock()
	if len(missing) == 0 {
		return out, nil
	}
	vecs, err := c.Inner.Embed(ctx, missing)
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(missing) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d inputs", len(vecs), len(missing))
	}
	c.mu.Lock()
	for i, vec := range vecs {
		out[missingIdx[i]] = vec
		c.putLocked(cacheKey(fp, missing[i]), vec)
	}
	c.mu.Unlock()
	return out, nil
}

func (c *CachedEmbedder) putLocked(key string, vec []float32) {
	if _, ok := c.items[key]; ok {
		c.items[key] = append([]float32(nil), vec...)
		return
	}
	if len(c.order) >= c.Max {
		old := c.order[0]
		c.order = c.order[1:]
		delete(c.items, old)
	}
	c.items[key] = append([]float32(nil), vec...)
	c.order = append(c.order, key)
}

func cacheKey(fp, text string) string {
	sum := sha256.Sum256([]byte(fp + "\n" + text))
	return hex.EncodeToString(sum[:])
}
