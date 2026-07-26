package main

import (
	"context"
	"fmt"
	"os"

	"github.com/dhcgn/EXIF-Batch-CLI/cmd"
)

// version, commit, and buildTime are injected at build time via -ldflags,
// e.g.:
//
//	go build -ldflags "-X main.version=$(git describe --tags) -X main.commit=$(git rev-parse --short HEAD) -X main.buildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

func main() {
	app := cmd.NewApp(version, commit, buildTime)
	if err := app.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
