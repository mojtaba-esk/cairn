package chunk

import "testing"

func BenchmarkMarkdown(b *testing.B) {
	src := []byte("# Title\n\n" + repeat("failover procedure line\n", 40))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Markdown(src, Options{MaxTokens: 64, Overlap: 8})
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
