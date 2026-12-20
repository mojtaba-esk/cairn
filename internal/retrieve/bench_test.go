package retrieve

import (
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func BenchmarkRRF(b *testing.B) {
	left := make([]store.Chunk, 20)
	right := make([]store.Chunk, 20)
	for i := 0; i < 20; i++ {
		left[i] = store.Chunk{ID: uuid.New(), Text: "left"}
		right[i] = store.Chunk{ID: uuid.New(), Text: "right"}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = RRFWithK(60, left, right)
	}
}
