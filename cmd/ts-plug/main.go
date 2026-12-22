package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/spf13/pflag"
	"github.com/tailscale/ts-plug/internal/plug"
	"github.com/tailscale/ts-plug/internal/proxy"
	"github.com/tailscale/ts-plug/internal/unplug"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	err := run(ctx, filepath.Base(os.Args[0]), os.Args[1:])
	stop()
	if err != nil && !errors.Is(err, pflag.ErrHelp) && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "ts-plug:", err)
		os.Exit(1)
	}
}

func dispatch(name string, args []string) (string, []string) {
	switch name {
	case "ts-unplug":
		return "unplug", args
	case "ts-unplug-proxy":
		return "proxy", args
	}
	if len(args) == 0 {
		return "help", nil
	}
	switch args[0] {
	case "unplug", "proxy", "help", "version":
		return args[0], args[1:]
	case "--version", "-V":
		return "version", args[1:]
	}
	return "", args
}

func run(ctx context.Context, name string, args []string) error {
	mode, args := dispatch(name, args)
	if mode == "help" {
		if len(args) > 1 {
			return errors.New("usage: ts-plug help [unplug|proxy]")
		}
		if len(args) == 1 {
			mode = args[0]
			if mode != "unplug" && mode != "proxy" {
				return fmt.Errorf("unknown help topic %q", mode)
			}
		} else {
			mode = ""
		}
		args = []string{"--help"}
	}
	switch mode {
	case "version":
		if len(args) != 0 {
			return errors.New("usage: ts-plug version")
		}
		fmt.Println("ts-plug", version())
		return nil
	case "unplug":
		return unplug.Run(ctx, args)
	case "proxy":
		return proxy.Run(ctx, args)
	default:
		return plug.Run(ctx, args)
	}
}

func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value[:min(12, len(setting.Value))]
		}
	}
	return "devel"
}
