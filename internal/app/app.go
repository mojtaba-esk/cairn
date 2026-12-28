// Package app implements ingest, search, and ask use-cases.
package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/ingest"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/retrieve"
	"github.com/mojtaba-esk/cairn/internal/ssrf"
	"github.com/mojtaba-esk/cairn/internal/store"
)

// App wires the core pipeline.
type App struct {
	Cfg      config.Config
	Store    *store.Store
	Embed    provider.Embedder
	Chat     provider.Chat
	Retrieve retrieve.Hybrid
	Ingest   ingest.Pipeline
	Rerank   retrieve.Reranker

	chatMu sync.Mutex
	chats  map[string]provider.Chat
}

// Open connects dependencies from config. Caller must Close.
func Open(ctx context.Context, cfg config.Config) (*App, error) {
	st, err := store.Open(ctx, cfg.Database.URL)
	if err != nil {
		return nil, err
	}
	emb, err := provider.NewEmbedder(cfg.Embed)
	if err != nil {
		st.Close()
		return nil, err
	}
	emb = provider.NewCachedEmbedder(emb, 8192)
	chat, err := provider.NewChat(cfg.Chat)
	if err != nil {
		st.Close()
		return nil, err
	}
	a := &App{
		Cfg:      cfg,
		Store:    st,
		Embed:    emb,
		Chat:     chat,
		Retrieve: retrieve.Hybrid{Store: st},
		Ingest: ingest.Pipeline{
			Store:  st,
			Embed:  emb,
			Config: cfg,
			Actor:  "cli",
			Guard: ssrf.Guard{
				AllowPrivate: cfg.Ingest.AllowPrivate,
				Allowlist:    cfg.Ingest.URLAllowlist,
			},
		},
	}
	if cfg.Retrieve.Rerank {
		a.Rerank = retrieve.LexicalReranker{}
	}
	return a, nil
}

// Close releases resources.
func (a *App) Close() {
	if a.Store != nil {
		a.Store.Close()
	}
}

// Ready checks DB connectivity and migrations/dim.
func (a *App) Ready(ctx context.Context) error {
	if err := a.Store.Ping(ctx); err != nil {
		return err
	}
	return a.Store.EnsureDim(ctx, a.Cfg.Embed.Dim)
}

// SearchHit is an API/CLI search result.
type SearchHit struct {
	ChunkID string   `json:"chunk_id"`
	Path    string   `json:"path"`
	Heading []string `json:"heading"`
	Lines   [2]int   `json:"lines"`
	Score   float64  `json:"score"`
	Source  string   `json:"source"`
	Text    string   `json:"text"`
}

// Search runs hybrid retrieval.
func (a *App) Search(ctx context.Context, question string) ([]store.Chunk, error) {
	if other, err := a.Store.CountFingerprints(ctx, a.Embed.Fingerprint()); err == nil && other > 0 {
		return nil, fmt.Errorf("embedding fingerprint mismatch: indexed chunks use a different model; run cairn reindex")
	}
	queryText := question
	if a.Cfg.Retrieve.Rewrite {
		queryText = generate.RewriteQuery(ctx, a.Chat, question)
	}
	topK := a.Cfg.Retrieve.TopK
	if topK <= 0 {
		topK = 5
	}
	candK := a.Cfg.Retrieve.CandidateK
	if candK < topK {
		candK = topK
	}
	hits, err := a.retrieveQuery(ctx, queryText, candK)
	if err != nil {
		return nil, err
	}
	if a.Cfg.Retrieve.Expand {
		expanded := retrieve.ExpandQuery(queryText+" "+question, hits)
		if expanded != "" && expanded != queryText && expanded != queryText+" "+question {
			more, err := a.retrieveQuery(ctx, expanded, candK)
			if err != nil {
				return nil, err
			}
			hits = retrieve.RRFWithK(a.Cfg.Retrieve.RRFK, hits, more)
			hits = retrieve.Diversify(hits, a.Cfg.Retrieve.DiversityCap)
			if candK > 0 && len(hits) > candK {
				hits = hits[:candK]
			}
		}
	}
	rankQuery := queryText + " " + question
	if a.Cfg.Retrieve.HeadingRank {
		hits, err = retrieve.AddSiblingCandidates(ctx, a.Store, hits)
		if err != nil {
			return nil, err
		}
		hits = retrieve.RankHeadings(rankQuery, hits)
	}
	hits = retrieve.PreferFactChunks(rankQuery, hits)
	hits = retrieve.PromoteIdentifierDocuments(rankQuery, hits)
	hits = retrieve.SelectDocuments(hits, topK, 2)
	if a.Cfg.Retrieve.TokenBudget > 0 {
		hits = retrieve.Pack(hits, a.Cfg.Retrieve.TokenBudget, nil)
	}
	if a.Cfg.Retrieve.ParentSection {
		hits, err = retrieve.ExpandParents(ctx, a.Store, hits)
		if err != nil {
			return nil, err
		}
		if a.Cfg.Retrieve.TokenBudget > 0 {
			hits = retrieve.Pack(hits, a.Cfg.Retrieve.TokenBudget, nil)
		}
	}
	if a.Rerank != nil {
		hits, err = a.Rerank.Rerank(ctx, question, hits)
		if err != nil {
			return nil, err
		}
	}
	if a.Cfg.Retrieve.Shuffle {
		hits = retrieve.ShuffleHits(hits)
	}
	return hits, nil
}

func (a *App) retrieveQuery(ctx context.Context, queryText string, candK int) ([]store.Chunk, error) {
	vecs, err := a.Embed.Embed(ctx, []string{queryText})
	if err != nil {
		return nil, err
	}
	q := retrieve.Query{
		Text:         queryText,
		Embedding:    vecs[0],
		Fingerprint:  a.Embed.Fingerprint(),
		TopK:         candK,
		RRFK:         a.Cfg.Retrieve.RRFK,
		FTSLanguage:  a.Cfg.Retrieve.FTSLanguage,
		DisableFTS:   a.Cfg.Retrieve.DisableFTS,
		DisableVec:   a.Cfg.Retrieve.DisableVector,
		EFSearch:     a.Cfg.Retrieve.EFSearch,
		Diversity:    a.Cfg.Retrieve.DiversityCap,
		VectorWeight: a.Cfg.Retrieve.VectorWeight,
		FTSWeight:    a.Cfg.Retrieve.FTSWeight,
	}
	return a.Retrieve.Retrieve(ctx, q)
}

// AskResult is the ask response.
type AskResult struct {
	Answer           string              `json:"answer"`
	Citations        []generate.Citation `json:"citations"`
	Abstained        bool                `json:"abstained"`
	InvalidCitations bool                `json:"invalid_citations"`
	Usage            provider.Usage      `json:"usage"`
	Hits             []store.Chunk       `json:"-"`
}

// Ask retrieves, maybe abstains, then generates a cited answer.
func (a *App) Ask(ctx context.Context, question string) (AskResult, error) {
	return a.AskHistory(ctx, question, nil)
}

// AskHistory is Ask with prior chat turns for follow-up questions.
func (a *App) AskHistory(ctx context.Context, question string, history []generate.Turn) (AskResult, error) {
	return a.AskHistoryChat(ctx, question, history, a.Chat)
}

// AskHistoryChat is AskHistory with an explicit chat backend.
func (a *App) AskHistoryChat(ctx context.Context, question string, history []generate.Turn, chat provider.Chat) (AskResult, error) {
	if chat == nil {
		chat = a.Chat
	}
	query := generate.RetrievalQuery(question, history)
	hits, err := a.Search(ctx, query)
	if err != nil {
		return AskResult{}, err
	}
	if generate.ShouldAbstain(generate.AbstainQuestion(question, history), hits, a.Cfg.Retrieve.MinScore, a.Cfg.Retrieve.MinCoverage) {
		return AskResult{
			Answer:    generate.AbstainMessage,
			Abstained: true,
			Citations: []generate.Citation{},
			Hits:      hits,
		}, nil
	}
	sys, user := generate.BuildPromptHistory(question, hits, history)
	ch, err := chat.Generate(ctx, provider.ChatRequest{System: sys, User: user, Temperature: 0, MaxTokens: 512})
	if err != nil {
		return AskResult{}, err
	}
	text, usage, err := provider.Collect(ctx, ch)
	if err != nil {
		return AskResult{}, err
	}
	parsed := generate.ParseCitations(text, hits)
	if generate.ModelUnknown(parsed.Answer) {
		return AskResult{
			Answer:    generate.AbstainMessage,
			Abstained: true,
			Citations: []generate.Citation{},
			Usage:     usage,
			Hits:      hits,
		}, nil
	}
	return AskResult{
		Answer:           parsed.Answer,
		Citations:        parsed.Citations,
		InvalidCitations: parsed.InvalidCitations,
		Usage:            usage,
		Hits:             hits,
	}, nil
}

// AskStream is like Ask but also returns the token channel after retrieval.
// The caller must drain the channel. If abstained is true, tokens is nil.
func (a *App) AskStream(ctx context.Context, question string) (hits []store.Chunk, abstained bool, tokens <-chan provider.Token, err error) {
	return a.AskStreamHistory(ctx, question, nil)
}

// AskStreamHistory is AskStream with prior chat turns for follow-up questions.
func (a *App) AskStreamHistory(ctx context.Context, question string, history []generate.Turn) (hits []store.Chunk, abstained bool, tokens <-chan provider.Token, err error) {
	return a.AskStreamHistoryChat(ctx, question, history, a.Chat)
}

// AskStreamHistoryChat is AskStreamHistory with an explicit chat backend.
func (a *App) AskStreamHistoryChat(ctx context.Context, question string, history []generate.Turn, chat provider.Chat) (hits []store.Chunk, abstained bool, tokens <-chan provider.Token, err error) {
	if chat == nil {
		chat = a.Chat
	}
	query := generate.RetrievalQuery(question, history)
	hits, err = a.Search(ctx, query)
	if err != nil {
		return nil, false, nil, err
	}
	if generate.ShouldAbstain(generate.AbstainQuestion(question, history), hits, a.Cfg.Retrieve.MinScore, a.Cfg.Retrieve.MinCoverage) {
		return hits, true, nil, nil
	}
	sys, user := generate.BuildPromptHistory(question, hits, history)
	tokens, err = chat.Generate(ctx, provider.ChatRequest{System: sys, User: user, Temperature: 0, MaxTokens: 512})
	return hits, false, tokens, err
}

// IngestPath ingests a local path.
func (a *App) IngestPath(ctx context.Context, path string) (ingest.Result, error) {
	return a.Ingest.IngestPath(ctx, path)
}

// Reindex clears chunks and document hashes so the next ingest rebuilds embeddings.
// It also applies the configured embedding dimension, which may change with the model.
func (a *App) Reindex(ctx context.Context) error {
	if err := a.Store.ClearChunks(ctx); err != nil {
		return err
	}
	return a.Store.ResetDim(ctx, a.Cfg.Embed.Dim)
}

// ParseID parses a UUID path parameter.
func ParseID(s string) (uuid.UUID, error) { return uuid.Parse(s) }
