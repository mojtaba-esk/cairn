package chunk

import "testing"

func FuzzSplit(f *testing.F) {
	f.Add("a.md", []byte("# Title\n\nbody\n"))
	f.Add("a.go", []byte("package p\nfunc F() {}\n"))
	f.Add("a.yaml", []byte("k: v\n"))
	f.Add("a.json", []byte(`{"k":"v"}`))
	f.Add("a.toml", []byte("[t]\nk = 1\n"))
	f.Add("a.rst", []byte("Title\n=====\n\nbody\n"))
	f.Fuzz(func(t *testing.T, path string, body []byte) {
		_, _ = Split(path, body, Options{MaxTokens: 64, Overlap: 8})
	})
}
