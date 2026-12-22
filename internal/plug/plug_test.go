package plug

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestListenerOptions(t *testing.T) {
	for _, input := range []string{
		"-n web -H80:9000 -N=53",
		"-nweb -H 80:9000 --dns --",
		"--hostname web --http-port 80:9000 --dns",
	} {
		var opts options
		want := []string{"app", "-hostname", "unchanged", "--", "-v"}
		got, err := opts.parse(append(strings.Fields(input), want...))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) || opts.Hostname != "web" || opts.http.In != 80 || opts.http.Out != 9000 || opts.https.IsSet() || opts.dns.Out != 53 {
			t.Errorf("parsed %q as %+v, child %q", input, opts, got)
		}
	}
	var opts options
	if _, err := opts.parse([]string{"--", "app"}); err != nil {
		t.Fatal(err)
	}
	if opts.https.String() != "443:8080" || !opts.https.IsSet() || opts.http.IsSet() || opts.dns.IsSet() {
		t.Error("expected only the default HTTPS mapping")
	}
}

func TestChildExitCancelsStartup(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := runChild(ctx, []string{os.Args[0], "-test.run=^$"}, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil || ctx.Err() != nil {
		t.Fatalf("child: %v, context: %v", err, ctx.Err())
	}
}

func TestStartupFailureStopsChild(t *testing.T) {
	failure := errors.New("listener failed")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := runChild(ctx, []string{"sleep", "60"}, func(context.Context) error { return failure })
	if !errors.Is(err, failure) || ctx.Err() != nil {
		t.Fatalf("got %v, context: %v", err, ctx.Err())
	}
}
