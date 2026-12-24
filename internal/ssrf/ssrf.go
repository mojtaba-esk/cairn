// Package ssrf blocks server-side request forgery for URL and git ingest.
package ssrf

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Guard validates outbound URLs after DNS resolution.
type Guard struct {
	AllowPrivate bool
	Allowlist    []string
	LookupIP     func(ctx context.Context, host string) ([]net.IP, error)
}

// CheckURL parses raw, resolves DNS, and rejects blocked addresses.
func (g Guard) CheckURL(ctx context.Context, raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("unsupported url scheme %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("url missing host")
	}
	lookup := g.LookupIP
	if lookup == nil {
		lookup = defaultLookup
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("resolve %s: no addresses", host)
	}
	for _, ip := range ips {
		if metadataIP(ip) {
			return nil, fmt.Errorf("blocked address %s for host %s", ip, host)
		}
		if g.allowed(host) {
			continue
		}
		if blocked(ip) && !g.AllowPrivate {
			return nil, fmt.Errorf("blocked address %s for host %s", ip, host)
		}
	}
	return u, nil
}

func (g Guard) allowed(host string) bool {
	host = strings.ToLower(host)
	for _, a := range g.Allowlist {
		if strings.EqualFold(a, host) {
			return true
		}
	}
	return false
}

func defaultLookup(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP)
	}
	return out, nil
}

// HTTPClient returns a client that re-checks DNS and redirects against the guard.
func (g Guard) HTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			lookup := g.LookupIP
			if lookup == nil {
				lookup = defaultLookup
			}
			ips, err := lookup(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("resolve %s: no addresses", host)
			}
			var last error
			for _, ip := range ips {
				if metadataIP(ip) {
					return nil, fmt.Errorf("blocked address %s for host %s", ip, host)
				}
				if blocked(ip) && !g.AllowPrivate && !g.allowed(host) {
					return nil, fmt.Errorf("blocked address %s for host %s", ip, host)
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				last = err
			}
			if last == nil {
				last = fmt.Errorf("resolve %s: no addresses", host)
			}
			return nil, last
		},
	}
	return &http.Client{
		Timeout:   60 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			_, err := g.CheckURL(req.Context(), req.URL.String())
			return err
		},
	}
}

func blocked(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	return metadataIP(ip)
}

func metadataIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 169 && ip4[1] == 254
	}
	return false
}
