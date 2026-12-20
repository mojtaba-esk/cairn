// Package ingest walks local directories and cloned git repositories and writes chunks.
package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	gogit "github.com/go-git/go-git/v5"
	gitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/chunk"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/ssrf"
	"github.com/mojtaba-esk/cairn/internal/store"
)

// Pipeline ingests files into the store.
type Pipeline struct {
	Store  *store.Store
	Embed  provider.Embedder
	Config config.Config
	Guard  ssrf.Guard
}

// Result summarizes an ingest run.
type Result struct {
	SourceID uuid.UUID
	Indexed  int
	Skipped  int
	Failed   int
	Deleted  int
}

// IngestPath ingests a local directory or file tree.
func (p Pipeline) IngestPath(ctx context.Context, root string) (Result, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	src, err := p.Store.UpsertSource(ctx, "dir", abs, p.Embed.Fingerprint())
	if err != nil {
		return Result{}, err
	}
	return p.ingestDir(ctx, src, abs)
}

var gitHTTPMu sync.Mutex

// IngestGit clones a remote repository after SSRF checks and ingests it.
func (p Pipeline) IngestGit(ctx context.Context, rawURL string) (Result, error) {
	if _, err := p.Guard.CheckURL(ctx, rawURL); err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "cairn-git-*")
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	gitHTTPMu.Lock()
	defer gitHTTPMu.Unlock()
	httpClient := p.Guard.HTTPClient()
	gitclient.InstallProtocol("https", githttp.NewClient(httpClient))
	gitclient.InstallProtocol("http", githttp.NewClient(httpClient))
	_, err = gogit.PlainCloneContext(ctx, dir, false, &gogit.CloneOptions{
		URL:          rawURL,
		Depth:        1,
		SingleBranch: true,
	})
	if err != nil {
		return Result{}, fmt.Errorf("git clone: %w", err)
	}
	src, err := p.Store.UpsertSource(ctx, "git", rawURL, p.Embed.Fingerprint())
	if err != nil {
		return Result{}, err
	}
	return p.ingestDir(ctx, src, dir)
}

func (p Pipeline) ingestDir(ctx context.Context, src store.Source, root string) (Result, error) {
	res := Result{SourceID: src.ID}
	var keep []string
	err := filepath.WalkDir(root, func(pName string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 && !p.Config.Ingest.FollowSymlinks {
			return nil
		}
		rel, err := filepath.Rel(root, pName)
		if err != nil {
			return err
		}
		if strings.HasPrefix(rel, "..") {
			return fmt.Errorf("path traversal blocked: %s", rel)
		}
		relSlash := filepath.ToSlash(rel)
		if !allowed(relSlash, p.Config.Ingest.Include, p.Config.Ingest.Exclude) {
			return nil
		}
		keep = append(keep, relSlash)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > p.Config.Ingest.MaxFileBytes {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", "file exceeds max_file_bytes")
			res.Failed++
			return nil
		}
		body, err := os.ReadFile(pName)
		if err != nil {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", err.Error())
			res.Failed++
			return nil
		}
		sum := sha256.Sum256(append([]byte(chunk.IndexVersion+"\n"), body...))
		hash := hex.EncodeToString(sum[:])
		if existing, err := p.Store.GetDocument(ctx, src.ID, relSlash); err == nil && existing.ContentHash == hash && existing.Status == "indexed" {
			res.Skipped++
			return nil
		}
		chunks, err := chunk.Split(relSlash, body, chunk.Options{MaxTokens: p.Config.Chunk.MaxTokens, Overlap: p.Config.Chunk.Overlap})
		if err != nil {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, hash, err.Error())
			res.Failed++
			return nil
		}
		texts := make([]string, len(chunks))
		for i, c := range chunks {
			texts[i] = chunk.IndexText(relSlash, c.HeadingTrail, c.Text)
		}
		var vecs [][]float32
		if len(texts) > 0 {
			vecs, err = embedBatches(ctx, p.Embed, texts, 16)
			if err != nil {
				return fmt.Errorf("embed %s: %w", relSlash, err)
			}
		}
		stored := make([]store.Chunk, len(chunks))
		fp := p.Embed.Fingerprint()
		for i, c := range chunks {
			stored[i] = store.Chunk{
				ID:                   uuid.New(),
				Ordinal:              i,
				Text:                 c.Text,
				HeadingTrail:         c.HeadingTrail,
				HeadingAnchor:        c.HeadingAnchor,
				StartLine:            c.StartLine,
				EndLine:              c.EndLine,
				Page:                 c.Page,
				TokenCount:           c.TokenCount,
				Embedding:            vecs[i],
				EmbeddingFingerprint: fp,
				Path:                 relSlash,
			}
		}
		doc := store.Document{
			ID:          uuid.New(),
			SourceID:    src.ID,
			Path:        relSlash,
			ContentHash: hash,
			Status:      "indexed",
		}
		if err := p.Store.ReplaceDocument(ctx, doc, stored, p.Config.Retrieve.FTSLanguage); err != nil {
			return err
		}
		res.Indexed++
		return nil
	})
	if err != nil {
		return res, err
	}
	before, _ := p.Store.ListDocumentPaths(ctx, src.ID)
	if err := p.Store.DeleteMissing(ctx, src.ID, keep); err != nil {
		return res, err
	}
	after, _ := p.Store.ListDocumentPaths(ctx, src.ID)
	res.Deleted = len(before) - len(after)
	if res.Deleted < 0 {
		res.Deleted = 0
	}
	return res, nil
}

func allowed(rel string, include, exclude []string) bool {
	for _, ex := range exclude {
		if globMatch(ex, rel) {
			return false
		}
	}
	if len(include) == 0 {
		return true
	}
	for _, in := range include {
		if globMatch(in, rel) {
			return true
		}
	}
	return false
}

func globMatch(pattern, rel string) bool {
	pattern = path.Clean(pattern)
	if strings.HasPrefix(pattern, "**/") {
		suf := strings.TrimPrefix(pattern, "**/")
		if ok, _ := path.Match(suf, path.Base(rel)); ok {
			return true
		}
		if ok, _ := path.Match(suf, rel); ok {
			return true
		}
		// match any suffix path
		parts := strings.Split(rel, "/")
		for i := range parts {
			sub := strings.Join(parts[i:], "/")
			if ok, _ := path.Match(suf, sub); ok {
				return true
			}
		}
		return false
	}
	ok, _ := path.Match(pattern, rel)
	return ok
}

func embedBatches(ctx context.Context, emb provider.Embedder, texts []string, size int) ([][]float32, error) {
	if size <= 0 {
		size = 16
	}
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += size {
		end := i + size
		if end > len(texts) {
			end = len(texts)
		}
		vecs, err := emb.Embed(ctx, texts[i:end])
		if err != nil {
			return nil, err
		}
		if len(vecs) != end-i {
			return nil, fmt.Errorf("embedder returned %d vectors for %d inputs", len(vecs), end-i)
		}
		out = append(out, vecs...)
	}
	return out, nil
}
