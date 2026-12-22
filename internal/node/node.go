package node

import (
	"context"
	"fmt"
	"log"
	"log/slog"

	"github.com/spf13/pflag"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

type Options struct {
	Dir, Hostname string
	Debug         bool
}

func (o *Options) Flags(fs *pflag.FlagSet, hostname, dir string) {
	fs.StringVar(&o.Dir, "dir", dir, "directory for Tailscale state")
	fs.StringVar(&o.Hostname, "hostname", hostname, "name on the tailnet")
	fs.BoolVar(&o.Debug, "debug-tsnet", false, "log tsnet debug messages")
}

func (o Options) Start(ctx context.Context) (*tsnet.Server, *ipnstate.Status, error) {
	ts := &tsnet.Server{Dir: o.Dir, Hostname: o.Hostname}
	if o.Debug {
		ts.Logf = log.Printf
	}
	st, err := ts.Up(ctx)
	if err != nil {
		ts.Close()
		return nil, nil, fmt.Errorf("start tsnet: %w", err)
	}
	slog.Info("tsnet started", "status", st.BackendState)
	return ts, st, nil
}
