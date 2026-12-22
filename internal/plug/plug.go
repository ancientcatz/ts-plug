// Copyright (c) Tailscale Inc & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package plug

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tailscale/ts-plug/internal/cli"
	"github.com/tailscale/ts-plug/internal/node"
	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

type options struct {
	node.Options
	readiness
	http, https, dns                        *PortMapFlag
	public                                  bool
	level                                   slog.Level
	dialTimeout, headerTimeout, idleTimeout time.Duration
}

func (o *options) parse(args []string) ([]string, error) {
	fs := cli.Flags(`ts-plug [options] -- COMMAND [ARG...]
       ts-plug unplug [options] HOST[:PORT]
       ts-plug proxy [options]

Run a command and share its service on the tailnet. By default, HTTPS
on port 443 forwards to localhost:8080.

  unplug   Forward a remote HTTP service to localhost
  proxy    Start a SOCKS5 or HTTP proxy
  version  Print the build version (-V, --version)
  help     Show usage for ts-plug, unplug or proxy (-h, --help)

Options for sharing a service:`)
	o.Flags(fs, "tsmultiplug", ".data")
	fs.StringVar(&o.endpoint, "wait-for-upstream", "", "wait for a 2xx response from this URL before joining the tailnet")
	fs.DurationVar(&o.period, "wait-for-upstream-period", 2*time.Second, "delay between readiness checks")
	fs.DurationVar(&o.timeout, "wait-for-upstream-timeout", 0, "maximum startup wait (0 disables the limit)")
	fs.StringVar(&o.Hostname, "hn", o.Hostname, "alias for --hostname")
	level := fs.StringP("log", "l", "info", "log level (debug, info, warn, error)")
	fs.BoolVar(&o.public, "public", false, "allow public HTTPS access through Funnel")
	fs.DurationVar(&o.dialTimeout, "dial-timeout", 2*time.Second, "upstream dial timeout (0 disables)")
	fs.DurationVar(&o.headerTimeout, "response-header-timeout", time.Second, "upstream response header timeout (0 disables)")
	fs.DurationVar(&o.idleTimeout, "idle-conn-timeout", 0, "idle connection timeout (0 disables)")
	listener := func(name, short string, in, out int) (*PortMapFlag, *bool) {
		ports := NewPortMapFlag(in, out)
		fs.VarP(ports, name+"-port", short, "port mapping (in:out or port)")
		return ports, fs.Bool(name, false, "enable "+strings.ToUpper(name))
	}
	var httpOn, httpsOn, dnsOn *bool
	o.http, httpOn = listener("http", "H", 80, 8080)
	o.https, httpsOn = listener("https", "S", 443, 8080)
	o.dns, dnsOn = listener("dns", "N", 53, 53)
	if err := cli.Parse(fs, args); err != nil {
		return nil, err
	}
	if err := o.readiness.validate(); err != nil {
		return nil, err
	}
	if fs.NArg() == 0 {
		return nil, errors.New("expected a command after --")
	}
	if err := o.level.UnmarshalText([]byte(*level)); err != nil {
		return nil, err
	}
	if o.dialTimeout < 0 || o.headerTimeout < 0 || o.idleTimeout < 0 {
		return nil, errors.New("timeouts cannot be negative")
	}
	// Historically, only an explicit port mapping suppresses default HTTPS.
	if !o.http.IsSet() && !o.https.IsSet() && !o.dns.IsSet() {
		*httpsOn = true
	}
	if *httpOn && !o.http.IsSet() {
		o.http.Set("")
	}
	if *httpsOn && !o.https.IsSet() {
		o.https.Set("")
	}
	if *dnsOn && !o.dns.IsSet() {
		o.dns.Set("")
	}
	return fs.Args(), nil
}

func Run(ctx context.Context, args []string) error {
	var o options
	command, err := o.parse(args)
	if err != nil {
		return err
	}
	slog.SetLogLoggerLevel(o.level)
	return runChild(ctx, command, o.serve)
}

func runChild(parent context.Context, command []string, serve func(context.Context) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), "TSPLUG_ACTIVE=1")
	cmd.Stdout = childLog("cmd > ")
	cmd.Stderr = childLog("cmd stderr> ")
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", command[0], err)
	}

	// Either the child or the listeners can stop first, even during tsnet login.
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		cancel()
	}()
	err := serve(ctx)
	cancel()
	childErr := <-done
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	if parent.Err() != nil {
		return nil
	}
	return childErr
}

type childLog string

func (prefix childLog) Write(p []byte) (int, error) {
	slog.Info(string(prefix) + strings.TrimSuffix(string(p), "\n"))
	return len(p), nil
}

func (o *options) serve(ctx context.Context) error {
	if err := o.wait(ctx); err != nil {
		return err
	}
	ts, st, err := o.Start(ctx)
	if err != nil {
		return err
	}
	defer o.Close(ts)
	lc, err := ts.LocalClient()
	if err != nil {
		return err
	}
	hostname := strings.TrimSuffix(st.Self.DNSName, ".")
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var listeners sync.WaitGroup
	if o.http.IsSet() {
		listeners.Go(func() { cancel(o.serveHTTP(ctx, ts, lc, hostname, o.http, false)) })
	}
	if o.https.IsSet() {
		listeners.Go(func() { cancel(o.serveHTTP(ctx, ts, lc, hostname, o.https, true)) })
	}
	if o.dns.IsSet() {
		listeners.Go(func() { cancel(startDNSListener(ctx, ts, lc, hostname, o.dns)) })
	}
	listeners.Wait()
	return context.Cause(ctx)
}

func (o *options) serveHTTP(ctx context.Context, ts *tsnet.Server, lc *local.Client, hostname string, ports *PortMapFlag, secure bool) error {
	addr := fmt.Sprintf(":%d", ports.In)
	scheme := "https"
	var ln net.Listener
	var err error
	switch {
	case !secure:
		scheme = "http"
		ln, err = ts.Listen("tcp", addr)
	case o.public:
		addr = ":443"
		ln, err = ts.ListenFunnel("tcp", addr)
	default:
		ln, err = ts.ListenTLS("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("listen on %s%s: %w", scheme, addr, err)
	}
	slog.Info("listening", "url", scheme+"://"+hostname+addr)
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: fmt.Sprintf("localhost:%d", ports.Out)})
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: o.dialTimeout}).DialContext,
		ResponseHeaderTimeout: o.headerTimeout,
		IdleConnTimeout:       o.idleTimeout,
	}
	defer transport.CloseIdleConnections()
	proxy.Transport = transport
	server := &http.Server{Handler: createWhoisHandler(lc, proxy)}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	if err := server.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// createWhoisHandler creates an HTTP handler that injects Tailscale user information
func createWhoisHandler(lc *local.Client, proxy *httputil.ReverseProxy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ul, dn, pp string

		who, err := lc.WhoIs(r.Context(), r.RemoteAddr)
		if err != nil {
			slog.Error("whois lookup failed", "error", err, "remote", r.RemoteAddr)
		} else if who.UserProfile != nil && who.UserProfile.LoginName != "tagged-devices" {
			slog.Debug("set Tailscale-* headers",
				slog.String("remote", r.RemoteAddr),
				slog.String("id", who.UserProfile.ID.String()),
			)

			ul = who.UserProfile.LoginName
			dn = who.UserProfile.DisplayName
			pp = who.UserProfile.ProfilePicURL
		}

		// always populate the headers, even if blank for security reasons.
		r.Header.Set("Tailscale-User-Login", ul)
		r.Header.Set("Tailscale-User-Name", dn)
		r.Header.Set("Tailscale-User-Profile-Pic", pp)

		proxy.ServeHTTP(w, r)
	}
}

type PortMapFlag struct {
	In    int
	Out   int
	isSet bool

	defaultIn  int
	defaultOut int
}

// NewPortMapFlag creates a new PortMapFlag with default in/out ports
func NewPortMapFlag(in, out int) *PortMapFlag {
	return &PortMapFlag{
		defaultIn:  in,
		defaultOut: out,
	}
}

func (p *PortMapFlag) String() string {
	if !p.isSet {
		return fmt.Sprintf("%d:%d", p.defaultIn, p.defaultOut)
	}
	return fmt.Sprintf("%d:%d", p.In, p.Out)
}

func (p *PortMapFlag) IsSet() bool {
	return p.isSet
}

func (*PortMapFlag) Type() string { return "port" }

func (p *PortMapFlag) Set(value string) error {
	in, out := p.defaultIn, p.defaultOut
	if value != "" {
		left, right, pair := strings.Cut(value, ":")
		if !pair {
			right = left
		}
		var errIn, errOut error
		in, errIn = strconv.Atoi(left)
		out, errOut = strconv.Atoi(right)
		if errIn != nil || errOut != nil || in < 1 || in > 65535 || out < 1 || out > 65535 {
			return fmt.Errorf("invalid port mapping %q", value)
		}
	}
	p.In, p.Out, p.isSet = in, out, true
	return nil
}
