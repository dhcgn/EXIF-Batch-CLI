package cmd

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

func newVersionCommand(version, commit, buildTime string) *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "Print version, commit, and build time",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			fmt.Printf("exif-batch %s (commit: %s, built: %s)\n", version, commit, buildTime)
			return nil
		},
	}
}
