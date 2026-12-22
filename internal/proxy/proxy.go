package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"

	"github.com/tailscale/ts-plug/internal/cli"
	"github.com/tailscale/ts-plug/internal/node"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/net/proxymux"
	"tailscale.com/net/socks5"
	"tailscale.com/tsnet"
)

type serveResult struct {
	name string
	err  error
}

type tailnetDialer struct {
	ts *tsnet.Server
	lc *local.Client
}

type loggingListener struct {
	net.Listener
	proxy string
}

func (ln loggingListener) Accept() (net.Conn, error) {
	conn, err := ln.Listener.Accept()
	if err != nil {
		return nil, err
	}
	slog.Debug("proxy connection accepted",
		slog.String("proxy", ln.proxy),
		slog.String("local", conn.LocalAddr().String()),
		slog.String("remote", conn.RemoteAddr().String()),
	)
	return conn, nil
}

func Run(ctx context.Context, args []string) error {
	fs := cli.Flags("ts-plug proxy --dir PATH [--socks5 ADDR] [--http ADDR]")
	var opts node.Options
	opts.Flags(fs, "tsunplug-proxy", "")
	verbose := fs.Bool("v", false, "log proxy connections")
	debug := fs.Bool("vv", false, "log proxy connections and tsnet debug messages")
	socks := fs.String("socks5", "", "SOCKS5 listen address")
	httpAddr := fs.String("http", "", "HTTP proxy listen address")
	noExitNode := fs.Bool("disable-exit-node", false, "disable automatic exit node selection")
	if err := cli.Parse(fs, args); err != nil {
		return err
	}
	if opts.Dir == "" {
		return errors.New("--dir is required")
	}
	if *socks == "" && *httpAddr == "" {
		return errors.New("specify --socks5 or --http")
	}
	if fs.NArg() != 0 {
		return errors.New("proxy clients supply the destination")
	}
	opts.Debug = opts.Debug || *debug
	verboseProxy := *verbose || *debug
	if verboseProxy {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})))
	}
	ts, _, err := opts.Start(ctx)
	if err != nil {
		return err
	}
	defer opts.Close(ts)
	lc, err := ts.LocalClient()
	if err != nil {
		return err
	}
	if !*noExitNode {
		if err := useExitNodeIfAvailable(ctx, lc); err != nil {
			slog.Warn("failed to configure tailnet exit node", slog.Any("error", err))
		}
	}
	dialer := (&tailnetDialer{ts: ts, lc: lc}).Dial

	serveErr := make(chan serveResult, 2)
	start := func(ln net.Listener, kind string) {
		if verboseProxy {
			ln = loggingListener{Listener: ln, proxy: kind}
		}
		if kind == "socks5" {
			startSOCKS5Proxy(ln, dialer, serveErr)
		} else {
			startHTTPProxy(ln, dialer, serveErr)
		}
		slog.Info("proxy listening", "protocol", kind, "local", ln.Addr())
	}
	if *socks == *httpAddr {
		ln, err := net.Listen("tcp", *socks)
		if err != nil {
			return err
		}
		defer ln.Close()
		sl, hl := proxymux.SplitSOCKSAndHTTP(ln)
		defer sl.Close()
		defer hl.Close()
		start(sl, "socks5")
		start(hl, "http")
	} else {
		for kind, addr := range map[string]string{"socks5": *socks, "http": *httpAddr} {
			if addr == "" {
				continue
			}
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return err
			}
			defer ln.Close()
			start(ln, kind)
		}
	}
	select {
	case <-ctx.Done():
	case result := <-serveErr:
		if result.err != nil && !errors.Is(result.err, net.ErrClosed) && !errors.Is(result.err, http.ErrServerClosed) {
			return fmt.Errorf("%s proxy: %w", result.name, result.err)
		}
	}
	return nil
}

func useExitNodeIfAvailable(ctx context.Context, lc *local.Client) error {
	suggestion, err := lc.SuggestExitNode(ctx)
	if err != nil {
		return fmt.Errorf("suggest exit node: %w", err)
	}
	if suggestion.ID == "" {
		slog.Info("no tailnet exit node available")
		return nil
	}

	prefs, err := lc.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:           ipn.Prefs{AutoExitNode: ipn.AnyExitNode},
		AutoExitNodeSet: true,
	})
	if err != nil {
		return fmt.Errorf("enable automatic exit node: %w", err)
	}

	slog.Info("automatic tailnet exit node enabled",
		slog.String("suggested_exit_node", string(suggestion.ID)),
		slog.String("suggested_exit_node_name", suggestion.Name),
		slog.String("selected_exit_node", string(prefs.ExitNodeID)),
	)
	return nil
}

func startSOCKS5Proxy(listener net.Listener, dialer func(context.Context, string, string) (net.Conn, error), serveErr chan<- serveResult) {
	proxy := &socks5.Server{
		Logf: func(format string, args ...any) {
			slog.Debug(fmt.Sprintf(format, args...))
		},
		Dialer: dialer,
	}
	go func() {
		serveErr <- serveResult{name: "socks5", err: proxy.Serve(listener)}
	}()
}

func startHTTPProxy(listener net.Listener, dialer func(context.Context, string, string) (net.Conn, error), serveErr chan<- serveResult) {
	server := &http.Server{
		Handler: httpProxyHandler(dialer),
	}
	go func() {
		serveErr <- serveResult{name: "http", err: server.Serve(listener)}
	}()
}

func httpProxyHandler(dialer func(context.Context, string, string) (net.Conn, error)) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			// The client supplies an absolute URL. Keep its destination intact.
			if ip, _, err := net.SplitHostPort(r.In.RemoteAddr); err == nil {
				r.Out.Header.Set("X-Forwarded-For", ip)
			}
		},
		Transport: &http.Transport{
			DialContext: dialer,
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.Debug("HTTP proxy request", slog.String("method", r.Method), slog.String("target", r.RequestURI))

		if r.Method != http.MethodConnect {
			if strings.HasPrefix(r.RequestURI, "/") || r.RequestURI == "*" {
				http.Error(w, "bogus RequestURI; must be absolute URL or CONNECT", http.StatusBadRequest)
				return
			}
			proxy.ServeHTTP(w, r)
			return
		}

		dst := r.RequestURI
		backend, err := dialer(r.Context(), "tcp", dst)
		if err != nil {
			w.Header().Set("Tailscale-Connect-Error", err.Error())
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer backend.Close()

		client, clientBuf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer client.Close()

		if _, err := io.WriteString(client, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
			return
		}

		var clientSrc io.Reader = clientBuf
		if clientBuf.Reader.Buffered() == 0 {
			clientSrc = client
		}

		errc := make(chan error, 2)
		go func() {
			_, err := io.Copy(client, backend)
			errc <- err
		}()
		go func() {
			_, err := io.Copy(backend, clientSrc)
			errc <- err
		}()
		<-errc
	})
}
