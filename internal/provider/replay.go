package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Cassette is a recorded provider response.
type Cassette struct {
	Kind     string      `json:"kind"`
	Request  string      `json:"request"`
	Embed    [][]float32 `json:"embed,omitempty"`
	ChatText string      `json:"chat_text,omitempty"`
	Usage    Usage       `json:"usage,omitempty"`
}

// Recorder wraps live providers and writes cassettes.
type Recorder struct {
	Dir      string
	Embedder Embedder
	Chatter  Chat
	Live     bool
	Replay   bool
}

func cassetteKey(kind, payload string) string {
	sum := sha256.Sum256([]byte(kind + "\n" + payload))
	return hex.EncodeToString(sum[:])
}

func (r Recorder) path(key string) string {
	return filepath.Join(r.Dir, key+".json")
}

// Fingerprint implements Embedder.
func (r Recorder) Fingerprint() string { return r.Embedder.Fingerprint() }

// Embed implements Embedder.
func (r Recorder) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	payload, _ := json.Marshal(inputs)
	key := cassetteKey("embed", string(payload)+"|"+r.Embedder.Fingerprint())
	if r.Replay {
		c, err := r.read(key)
		if err != nil {
			return nil, err
		}
		return c.Embed, nil
	}
	vecs, err := r.Embedder.Embed(ctx, inputs)
	if err != nil {
		return nil, err
	}
	if r.Live {
		_ = r.write(key, Cassette{Kind: "embed", Request: string(payload), Embed: vecs})
	}
	return vecs, nil
}

// Generate implements Chat.
func (r Recorder) Generate(ctx context.Context, req ChatRequest) (<-chan Token, error) {
	payload, _ := json.Marshal(req)
	key := cassetteKey("chat", string(payload))
	if r.Replay {
		c, err := r.read(key)
		if err != nil {
			return nil, err
		}
		ch := make(chan Token, 2)
		go func() {
			defer close(ch)
			ch <- Token{Text: c.ChatText}
			ch <- Token{Done: true, Usage: c.Usage}
		}()
		return ch, nil
	}
	ch, err := r.Chatter.Generate(ctx, req)
	if err != nil {
		return nil, err
	}
	text, usage, err := Collect(ctx, ch)
	if err != nil {
		return nil, err
	}
	if r.Live {
		_ = r.write(key, Cassette{Kind: "chat", Request: string(payload), ChatText: text, Usage: usage})
	}
	out := make(chan Token, 2)
	go func() {
		defer close(out)
		out <- Token{Text: text}
		out <- Token{Done: true, Usage: usage}
	}()
	return out, nil
}

func (r Recorder) read(key string) (Cassette, error) {
	b, err := os.ReadFile(r.path(key))
	if err != nil {
		return Cassette{}, fmt.Errorf("replay cassette missing for %s: re-run with --mode live to record (%w)", key[:12], err)
	}
	var c Cassette
	if err := json.Unmarshal(b, &c); err != nil {
		return Cassette{}, err
	}
	return c, nil
}

func (r Recorder) write(key string, c Cassette) error {
	if err := os.MkdirAll(r.Dir, 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path(key), b, 0o600)
}
