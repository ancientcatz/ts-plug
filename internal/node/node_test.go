package node

import (
	"slices"
	"testing"

	"github.com/tailscale/ts-plug/internal/cli"
)

func TestNodeFlags(t *testing.T) {
	var opts Options
	fs := cli.Flags("test")
	opts.Flags(fs, "web", "state")
	if opts.logout || len(opts.tags) != 0 {
		t.Fatal("expected persistent login and no tags by default")
	}
	if err := cli.Parse(fs, []string{"--advertise-tags", "tag:web,tag:ci", "--logout-on-exit"}); err != nil {
		t.Fatal(err)
	}
	if !opts.logout || !slices.Equal(opts.tags, []string{"tag:web", "tag:ci"}) {
		t.Fatalf("parsed %+v", opts)
	}
	if err := fs.Set("advertise-tags", "web"); err == nil {
		t.Fatal("accepted a tag without the tag: prefix")
	}
}
