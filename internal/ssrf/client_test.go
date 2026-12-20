package ssrf

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPClientBlocksLoopbackDial(t *testing.T) {
	t.Parallel()
	g := Guard{LookupIP: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("127.0.0.1")}, nil
	}}
	client := g.HTTPClient()
	req, err := http.NewRequest(http.MethodGet, "http://example.internal/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("expected blocked dial")
	}
}

func TestUnsupportedScheme(t *testing.T) {
	t.Parallel()
	if _, err := (Guard{}).CheckURL(context.Background(), "ftp://example.com/x"); err == nil {
		t.Fatal("expected scheme error")
	}
}

func TestHTTPClientAllowsPublicTestServer(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)
	g := Guard{AllowPrivate: true}
	resp, err := g.HTTPClient().Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
