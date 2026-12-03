package main

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/njverse/Ticket.md/internal/cli"
)

var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	os.Exit(run())
}

func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	return cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, buildVersion())
}
