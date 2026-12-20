package cairnmcp

import (
	"encoding/json"
	"testing"
)

func FuzzMCPToolArgs(f *testing.F) {
	f.Add([]byte(`{"query":"failover"}`))
	f.Add([]byte(`{"question":"why"}`))
	f.Add([]byte(`{"id":"not-a-uuid"}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		var s searchIn
		_ = json.Unmarshal(body, &s)
		var a askIn
		_ = json.Unmarshal(body, &a)
		var c chunkIn
		_ = json.Unmarshal(body, &c)
	})
}
