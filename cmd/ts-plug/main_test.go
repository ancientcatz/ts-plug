package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func TestDispatch(t *testing.T) {
	for _, tt := range []struct{ name, input, mode, rest string }{
		{"ts-plug", "", "help", ""},
		{"ts-plug", "-n demo -- proxy -v", "", "-n demo -- proxy -v"},
		{"ts-plug", "-- unplug", "", "-- unplug"},
		{"ts-plug", "python -m http.server", "", "python -m http.server"},
		{"ts-plug", "unplug --dir state host", "unplug", "--dir state host"},
		{"ts-plug", "proxy -vv", "proxy", "-vv"},
		{"ts-unplug", "proxy", "unplug", "proxy"},
		{"ts-unplug-proxy", "-v", "proxy", "-v"},
		{"ts-plug", "--version", "version", ""},
		{"ts-plug", "-V", "version", ""},
	} {
		mode, args := dispatch(tt.name, strings.Fields(tt.input))
		if mode != tt.mode || !slices.Equal(args, strings.Fields(tt.rest)) {
			t.Errorf("%s %s: got %q %q", tt.name, tt.input, mode, args)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, input := range []string{
		"",
		"-h",
		"--help",
		"help proxy",
		"unplug -h",
		"unplug -dstate -p8080 --help",
		"proxy -vDd state -s localhost:1080 -Hlocalhost:8080 -h",
		"proxy -vv --http localhost:8080 --help",
	} {
		if err := run(t.Context(), "ts-plug", strings.Fields(input)); !errors.Is(err, pflag.ErrHelp) {
			t.Errorf("%q: %v", input, err)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, input := range []string{
		"unplug host",
		"unplug --dir state",
		"proxy --dir state",
		"proxy --http :8080",
		"proxy --dir state --socks5 :1080 extra",
		"--hostname demo",
		"--dns-port 10:20:30 -- cmd",
		"--dial-timeout -1s -- cmd",
	} {
		if err := run(t.Context(), "ts-plug", strings.Fields(input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
