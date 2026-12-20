package ssrf

import (
	"context"
	"net"
	"testing"
)

func TestBlocksLoopback(t *testing.T) {
	t.Parallel()
	g := Guard{LookupIP: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("127.0.0.1")}, nil
	}}
	if _, err := g.CheckURL(context.Background(), "https://example.internal/repo.git"); err == nil {
		t.Fatal("expected block")
	}
}

func TestBlocksMetadata(t *testing.T) {
	t.Parallel()
	g := Guard{LookupIP: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("169.254.169.254")}, nil
	}}
	if _, err := g.CheckURL(context.Background(), "http://metadata.google.internal/"); err == nil {
		t.Fatal("expected block")
	}
}

func TestAllowsPublic(t *testing.T) {
	t.Parallel()
	g := Guard{LookupIP: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("1.1.1.1")}, nil
	}}
	if _, err := g.CheckURL(context.Background(), "https://example.com/repo.git"); err != nil {
		t.Fatal(err)
	}
}

func TestAllowlist(t *testing.T) {
	t.Parallel()
	g := Guard{
		Allowlist: []string{"git.internal"},
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("10.0.0.5")}, nil
		},
	}
	if _, err := g.CheckURL(context.Background(), "https://git.internal/r.git"); err != nil {
		t.Fatal(err)
	}
}
