package plug

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
)

// Wrap the accepted socket before httptest adds TLS, as ListenFunnel does.
type funnelListener struct {
	net.Listener
	src netip.AddrPort
}

func (l funnelListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &ipn.FunnelConn{Conn: c, Src: l.src}, nil
}

func TestForwardedIdentity(t *testing.T) {
	for _, tc := range []struct{ name, src, proto, ip, login string }{
		{"Funnel IPv4", "203.0.113.7:4567", "https", "203.0.113.7", ""},
		{"Funnel IPv6", "[2001:db8::1]:4567", "https", "2001:db8::1", ""},
		{"direct HTTPS", "", "https", "127.0.0.1", "alice@example.com"},
		{"direct HTTP", "", "http", "127.0.0.1", "alice@example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := map[string]string{
				"X-Forwarded-For":            tc.ip,
				"X-Real-IP":                  tc.ip,
				"X-Forwarded-Proto":          tc.proto,
				"X-Forwarded-Host":           "app.example.com",
				"Forwarded":                  "",
				"Tailscale-User-Login":       tc.login,
				"Tailscale-User-Name":        "",
				"Tailscale-User-Profile-Pic": "",
			}
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != "app.example.com" || r.RequestURI != "/path?q=1" {
					t.Errorf("unexpected host or path: %s %s", r.Host, r.RequestURI)
				}
				for name, value := range want {
					if got := r.Header.Get(name); got != value || len(r.Header.Values(name)) > 1 {
						t.Errorf("%s = %q, want %q", name, r.Header.Values(name), value)
					}
				}
			}))
			defer backend.Close()
			target, err := url.Parse(backend.URL)
			if err != nil {
				t.Fatal(err)
			}
			front := httptest.NewUnstartedServer(serviceProxy(target, func(_ context.Context, addr string) (*apitype.WhoIsResponse, error) {
				if tc.src != "" {
					t.Errorf("unexpected WhoIs for relay %s", addr)
				}
				return &apitype.WhoIsResponse{UserProfile: &tailcfg.UserProfile{LoginName: "alice@example.com"}}, nil
			}))
			front.Config.ConnContext = clientContext
			if tc.src != "" {
				front.Listener = funnelListener{front.Listener, netip.MustParseAddrPort(tc.src)}
			}
			if tc.proto == "https" {
				front.StartTLS()
			} else {
				front.Start()
			}
			defer front.Close()
			req, err := http.NewRequestWithContext(t.Context(), "GET", front.URL+"/path?q=1", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = "app.example.com"
			for name := range want {
				req.Header.Set(name, "spoofed")
			}
			resp, err := front.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatal(resp.Status)
			}
		})
	}
}
