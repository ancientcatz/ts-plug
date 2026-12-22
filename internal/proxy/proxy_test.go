package proxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/proxymux"
)

func TestMagicDNS(t *testing.T) {
	ip := netip.MustParseAddr("100.64.0.1")
	st := &ipnstate.Status{Self: &ipnstate.PeerStatus{DNSName: "web.example.ts.net.", TailscaleIPs: []netip.Addr{ip}}}
	if got := lookupMagicDNS(st, "tcp", "web"); len(got) != 0 {
		t.Fatalf("unexpected short name match: %v", got)
	}
	st.CurrentTailnet = &ipnstate.TailnetStatus{MagicDNSSuffix: "example.ts.net"}
	for _, name := range []string{"WEB", "web.example.ts.net."} {
		if got := lookupMagicDNS(st, "tcp4", name); len(got) != 1 || got[0] != ip {
			t.Fatalf("%s resolved to %v", name, got)
		}
	}
	if got := lookupMagicDNS(st, "tcp6", "web"); len(got) != 0 {
		t.Fatalf("IPv6 lookup returned %v", got)
	}
}

func TestForwardProxy(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.RequestURI) })
	plain := httptest.NewServer(handler)
	defer plain.Close()
	secure := httptest.NewTLSServer(handler)
	defer secure.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	socks, web := proxymux.SplitSOCKSAndHTTP(ln)
	done := make(chan serveResult, 2)
	dial := (&net.Dialer{}).DialContext
	startSOCKS5Proxy(socks, dial, done)
	startHTTPProxy(web, dial, done)
	for _, scheme := range []string{"socks5", "http"} {
		t.Run(scheme, func(t *testing.T) {
			tr := secure.Client().Transport.(*http.Transport).Clone()
			tr.Proxy = http.ProxyURL(&url.URL{Scheme: scheme, Host: ln.Addr().String()})
			defer tr.CloseIdleConnections()
			client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
			for _, server := range []*httptest.Server{plain, secure} {
				resp, err := client.Get(server.URL + "/example?q=1")
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || string(got) != "/example?q=1" {
					t.Fatalf("%s: %q, %v", server.URL, got, err)
				}
			}
		})
	}
}
