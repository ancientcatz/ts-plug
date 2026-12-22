package node

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/pflag"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
)

type Options struct {
	Dir, Hostname string
	tags          []string
	logout        bool
	Debug         bool
}

func (o *Options) Flags(fs *pflag.FlagSet, hostname, dir string) {
	fs.StringVarP(&o.Dir, "dir", "d", dir, "directory for Tailscale state")
	fs.StringVarP(&o.Hostname, "hostname", "n", hostname, "name on the tailnet")
	fs.BoolVar(&o.logout, "logout-on-exit", false, "log this node out of Tailscale on shutdown")
	fs.Func("advertise-tags", "comma-separated Tailscale tags (tag:web,tag:dev)", func(value string) error {
		for tag := range strings.SplitSeq(value, ",") {
			if err := tailcfg.CheckTag(tag); err != nil {
				return err
			}
			o.tags = append(o.tags, tag)
		}
		return nil
	})
	fs.BoolVarP(&o.Debug, "debug-tsnet", "D", false, "log tsnet debug messages")
}

func (o Options) Start(ctx context.Context) (*tsnet.Server, *ipnstate.Status, error) {
	ts := &tsnet.Server{Dir: o.Dir, Hostname: o.Hostname, AdvertiseTags: o.tags}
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

func (o Options) Close(ts *tsnet.Server) {
	defer ts.Close()
	if !o.logout {
		return
	}
	// Shutdown usually starts with an already canceled command context.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lc, err := ts.LocalClient()
	if err == nil {
		err = lc.Logout(ctx)
	}
	if err != nil {
		slog.Warn("could not log out of Tailscale", "error", err)
	}
}
