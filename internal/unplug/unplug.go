package unplug

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/tailscale/ts-plug/internal/cli"
	"github.com/tailscale/ts-plug/internal/node"
)

func Run(ctx context.Context, args []string) error {
	fs := cli.Flags("ts-plug unplug --dir PATH [--port PORT] HOST[:PORT]")
	var opts node.Options
	opts.Flags(fs, "tsunplug", "")
	port := fs.IntP("port", "p", 80, "local HTTP port")
	if err := cli.Parse(fs, args); err != nil {
		return err
	}
	if opts.Dir == "" {
		return errors.New("--dir is required")
	}
	if fs.NArg() != 1 {
		return errors.New("expected one remote address")
	}
	if *port < 0 || *port > 65535 {
		return fmt.Errorf("invalid local port %d", *port)
	}
	remote := fs.Arg(0)
	if net.ParseIP(remote) != nil {
		remote = net.JoinHostPort(remote, "80")
	} else if _, _, err := net.SplitHostPort(remote); err != nil {
		remote = net.JoinHostPort(strings.TrimSuffix(strings.TrimPrefix(remote, "["), "]"), "80")
	}
	target, err := url.Parse("http://" + remote)
	if err != nil || target.Host != remote || target.Hostname() == "" || target.Port() == "" {
		return fmt.Errorf("invalid remote address %q", fs.Arg(0))
	}
	ts, _, err := opts.Start(ctx)
	if err != nil {
		return err
	}
	defer opts.Close(ts)
	ln, err := net.Listen("tcp", net.JoinHostPort("localhost", strconv.Itoa(*port)))
	if err != nil {
		return err
	}
	slog.Info("forwarding HTTP", "local", ln.Addr(), "remote", remote)
	server := &http.Server{Handler: forwarder(target, ts.Dial)}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	if err := server.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func forwarder(target *url.URL, dial func(context.Context, string, string) (net.Conn, error)) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = &http.Transport{DialContext: dial}
	return proxy
}
