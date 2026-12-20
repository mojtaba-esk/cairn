// Package usererr documents cause-and-remedy messages for common operator failures.
package usererr

// Message is a user-facing error with a fix.
type Message struct {
	Cause  string
	Remedy string
}

func (m Message) Error() string {
	return m.Cause + ". Fix: " + m.Remedy
}

// Catalog is the top operator failure modes.
func Catalog() []Message {
	return []Message{
		{Cause: "postgres is unreachable", Remedy: "start Postgres with docker compose -f deploy/docker-compose.yml up -d postgres and set CAIRN_DATABASE_URL"},
		{Cause: "pgvector extension is missing", Remedy: "use pgvector/pgvector:pg16 or CREATE EXTENSION vector"},
		{Cause: "migrations are pending", Remedy: "run cairn migrate up"},
		{Cause: "embedding dimension mismatch", Remedy: "cairn reindex && cairn ingest <path> after setting embed.dim to the model dimension"},
		{Cause: "embedding fingerprint mismatch", Remedy: "cairn reindex and ingest again after changing embed.provider or embed.model"},
		{Cause: "embed provider is unreachable", Remedy: "start the embed provider or switch embed.provider to fake"},
		{Cause: "chat provider is unreachable", Remedy: "start the chat provider or switch chat.provider to fake"},
		{Cause: "config file has an unknown field", Remedy: "remove the unknown key or fix the spelling in cairn.yaml"},
		{Cause: "ingest path does not exist", Remedy: "pass a readable directory or an https git URL"},
		{Cause: "git URL blocked by SSRF guard", Remedy: "use a public https URL or add the host to ingest.url_allowlist"},
		{Cause: "replay cassette missing", Remedy: "re-run cairn eval run --mode live to record cassettes"},
		{Cause: "missing bearer token", Remedy: "send Authorization: Bearer <key> or disable auth.enabled"},
		{Cause: "API key lacks required scope", Remedy: "use a key with read, ingest, or admin scope"},
		{Cause: "file exceeds max_file_bytes", Remedy: "raise ingest.max_file_bytes or split the file"},
		{Cause: "cairn.yaml already exists", Remedy: "pass cairn init --force to overwrite, or edit the existing file"},
	}
}
