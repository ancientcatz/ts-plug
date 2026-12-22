// Copyright (c) Tailscale Inc & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package plug

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"net/http/httputil"
	"net/netip"
	"net/url"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
)

type funnelSourceKey struct{}

// ListenFunnel accepts both public and tailnet connections. Only public
// connections carry a FunnelConn beneath TLS.
func clientContext(ctx context.Context, conn net.Conn) context.Context {
	if c, ok := conn.(*tls.Conn); ok {
		conn = c.NetConn()
	}
	if c, ok := conn.(*ipn.FunnelConn); ok {
		return context.WithValue(ctx, funnelSourceKey{}, c.Src.Addr().Unmap())
	}
	return ctx
}

type whoIsFunc func(context.Context, string) (*apitype.WhoIsResponse, error)

func serviceProxy(target *url.URL, whoIs whoIsFunc) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host
		r.SetXForwarded()

		h := r.Out.Header
		h.Del("X-Real-IP")
		h.Del("Tailscale-User-Login")
		h.Del("Tailscale-User-Name")
		h.Del("Tailscale-User-Profile-Pic")
		ctx := r.In.Context()
		if src, ok := ctx.Value(funnelSourceKey{}).(netip.Addr); ok {
			// The relay's address and tailnet identity do not belong to the visitor.
			h.Del("X-Forwarded-For")
			if src.IsValid() {
				h.Set("X-Forwarded-For", src.String())
				h.Set("X-Real-IP", src.String())
			}
			return
		}

		if ip := h.Get("X-Forwarded-For"); ip != "" {
			h.Set("X-Real-IP", ip)
		}
		who, err := whoIs(ctx, r.In.RemoteAddr)
		if err != nil {
			slog.Error("whois lookup failed", "error", err, "remote", r.In.RemoteAddr)
			return
		}
		if p := who.UserProfile; p != nil && p.LoginName != "tagged-devices" {
			h.Set("Tailscale-User-Login", p.LoginName)
			h.Set("Tailscale-User-Name", p.DisplayName)
			h.Set("Tailscale-User-Profile-Pic", p.ProfilePicURL)
		}
	}}
}
