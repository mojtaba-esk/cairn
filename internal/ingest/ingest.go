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
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
	gitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/capture"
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
	Actor  string
}

// Result summarizes an ingest run.
type Result struct {
	SourceID uuid.UUID
	Indexed  int
	Skipped  int
	Failed   int
	Deleted  int
	Ignored  int
	Binary   int
	ByExt    map[string]int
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
	res := Result{SourceID: src.ID, ByExt: map[string]int{}}
	ignore, err := loadIgnore(root, p.Config.Ingest.RespectGitignore)
	if err != nil {
		return res, err
	}
	var keep []string
	type fileJob struct{ abs, rel string }
	var jobs []fileJob
	err = filepath.WalkDir(root, func(pName string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relWalk, relErr := filepath.Rel(root, pName)
		if relErr != nil {
			return relErr
		}
		relSlashWalk := filepath.ToSlash(relWalk)
		if relSlashWalk == "." {
			relSlashWalk = ""
		}
		if ignore != nil && relSlashWalk != "" && ignore.Match(strings.Split(relSlashWalk, "/"), d.IsDir()) {
			res.Ignored++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if skipIngestDir(base) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 && !p.Config.Ingest.FollowSymlinks {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if _, err := ConfineFile(root, pName); err != nil {
				return nil
			}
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
		jobs = append(jobs, fileJob{abs: pName, rel: relSlash})
		return nil
	})
	if err != nil {
		return res, err
	}
	// Keep document write order stable so retrieval ties and HNSW inserts stay deterministic.
	var mu sync.Mutex
	for _, job := range jobs {
		if err := p.ingestFile(ctx, src, root, job.abs, job.rel, &res, &mu); err != nil {
			return res, err
		}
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
	actor := p.Actor
	if actor == "" {
		actor = "cli"
	}
	if err := p.Store.Audit(ctx, actor, "ingest", src.URI); err != nil {
		return res, fmt.Errorf("audit ingest: %w", err)
	}
	return res, nil
}

func (p Pipeline) ingestFile(ctx context.Context, src store.Source, root, abs, relSlash string, res *Result, mu *sync.Mutex) error {
	if p.Config.Ingest.FollowSymlinks {
		real, err := ConfineFile(root, abs)
		if err != nil {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", "symlink escapes ingest root")
			mu.Lock()
			res.Failed++
			mu.Unlock()
			return nil
		}
		abs = real
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if info.Size() > p.Config.Ingest.MaxFileBytes {
		_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", "file exceeds max_file_bytes")
		mu.Lock()
		res.Failed++
		mu.Unlock()
		return nil
	}
	body, err := os.ReadFile(abs)
	if err != nil {
		_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", err.Error())
		mu.Lock()
		res.Failed++
		mu.Unlock()
		return nil
	}
	if strings.ToLower(filepath.Ext(relSlash)) != ".pdf" && chunk.IsBinary(body) {
		_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, "", "binary file skipped")
		mu.Lock()
		res.Binary++
		res.Failed++
		mu.Unlock()
		return nil
	}
	pdf := strings.ToLower(filepath.Ext(relSlash)) == ".pdf"
	if !pdf {
		next, err := p.applySecretPolicy(ctx, src.ID, relSlash, body, res, mu)
		if err != nil || next == nil {
			return err
		}
		body = next
	}
	sum := sha256.Sum256(append([]byte(chunk.IndexVersion+"\n"), body...))
	hash := hex.EncodeToString(sum[:])
	if existing, err := p.Store.GetDocument(ctx, src.ID, relSlash); err == nil && existing.ContentHash == hash && existing.Status == "indexed" {
		mu.Lock()
		res.Skipped++
		mu.Unlock()
		return nil
	}
	chunks, err := chunk.Split(relSlash, body, chunk.Options{MaxTokens: p.Config.Chunk.MaxTokens, Overlap: p.Config.Chunk.Overlap})
	if err != nil {
		_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, hash, err.Error())
		mu.Lock()
		res.Failed++
		mu.Unlock()
		return nil
	}
	if pdf {
		var joined strings.Builder
		for _, c := range chunks {
			joined.WriteString(c.Text)
			joined.WriteByte('\n')
		}
		next, err := p.applySecretPolicy(ctx, src.ID, relSlash, []byte(joined.String()), res, mu)
		if err != nil || next == nil {
			return err
		}
		for i := range chunks {
			text, _ := capture.Redact(chunks[i].Text)
			chunks[i].Text = text
		}
		var after strings.Builder
		for _, c := range chunks {
			after.WriteString(c.Text)
			after.WriteByte('\n')
		}
		if _, leftover := capture.Redact(after.String()); leftover.Total() > 0 {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, hash, "secrets detected across chunk boundaries")
			mu.Lock()
			res.Failed++
			mu.Unlock()
			return nil
		}
		_ = next
	}
	headings := make([][]string, len(chunks))
	anchors := make([]string, len(chunks))
	bodies := make([]string, len(chunks))
	for i, c := range chunks {
		headings[i] = c.HeadingTrail
		anchors[i] = c.HeadingAnchor
		bodies[i] = c.Text
	}
	texts := chunk.IndexDocument(relSlash, headings, anchors, bodies)
	var vecs [][]float32
	if len(texts) > 0 {
		vecs, err = embedBatches(ctx, p.Embed, texts, 16, 4)
		if err != nil {
			_ = p.Store.MarkDocumentFailed(ctx, src.ID, relSlash, hash, err.Error())
			mu.Lock()
			res.Failed++
			mu.Unlock()
			return nil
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
	ext := strings.ToLower(filepath.Ext(relSlash))
	if ext == "" {
		ext = "(none)"
	}
	mu.Lock()
	res.Indexed++
	res.ByExt[ext]++
	mu.Unlock()
	return nil
}

func loadIgnore(root string, enabled bool) (gitignore.Matcher, error) {
	if !enabled {
		return nil, nil
	}
	var patterns []gitignore.Pattern
	err := filepath.WalkDir(root, func(pName string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != ".gitignore" {
			return nil
		}
		body, err := os.ReadFile(pName)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(pName))
		if err != nil {
			return err
		}
		var domain []string
		if rel != "." {
			domain = strings.Split(filepath.ToSlash(rel), "/")
		}
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			patterns = append(patterns, gitignore.ParsePattern(line, domain))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(patterns) == 0 {
		return nil, nil
	}
	return gitignore.NewMatcher(patterns), nil
}

func skipIngestDir(base string) bool {
	switch base {
	case ".git", "node_modules", ".agents", ".claude", ".cursor":
		return true
	default:
		return false
	}
}

func allowed(rel string, include, exclude []string) bool {
	for _, part := range strings.Split(rel, "/") {
		if skipIngestDir(part) {
			return false
		}
	}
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

func embedBatches(ctx context.Context, emb provider.Embedder, texts []string, size, workers int) ([][]float32, error) {
	if size <= 0 {
		size = 16
	}
	if workers <= 0 {
		workers = 1
	}
	type job struct {
		start, end int
	}
	var jobs []job
	for i := 0; i < len(texts); i += size {
		end := i + size
		if end > len(texts) {
			end = len(texts)
		}
		jobs = append(jobs, job{start: i, end: end})
	}
	out := make([][]float32, len(texts))
	errCh := make(chan error, len(jobs))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, jb := range jobs {
		jb := jb
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()
			vecs, err := emb.Embed(ctx, texts[jb.start:jb.end])
			if err != nil {
				errCh <- err
				return
			}
			if len(vecs) != jb.end-jb.start {
				errCh <- fmt.Errorf("embedder returned %d vectors for %d inputs", len(vecs), jb.end-jb.start)
				return
			}
			copy(out[jb.start:jb.end], vecs)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p Pipeline) applySecretPolicy(ctx context.Context, sourceID uuid.UUID, relSlash string, body []byte, res *Result, mu *sync.Mutex) ([]byte, error) {
	redacted, counts := capture.Redact(string(body))
	if counts.Total() == 0 {
		return body, nil
	}
	switch p.Config.Ingest.SecretsMode {
	case "fail":
		_ = p.Store.MarkDocumentFailed(ctx, sourceID, relSlash, "", "secrets detected")
		mu.Lock()
		res.Failed++
		mu.Unlock()
		return nil, fmt.Errorf("secrets detected in %s", relSlash)
	case "skip":
		_ = p.Store.MarkDocumentFailed(ctx, sourceID, relSlash, "", "secrets detected; file skipped")
		mu.Lock()
		res.Failed++
		mu.Unlock()
		return nil, nil
	default:
		return []byte(redacted), nil
	}
}
