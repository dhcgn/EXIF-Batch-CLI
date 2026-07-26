// Package cmd wires the exif-batch CLI: commands, flags, and the
// config/scanner/exif/ui pipeline (docs/ARCHITECTURE.md "CLI Layer").
package cmd

import "github.com/urfave/cli/v3"

// NewApp builds the root exif-batch command with its "run" and "version"
// subcommands.
func NewApp(version, commit, buildTime string) *cli.Command {
	return &cli.Command{
		Name:  "exif-batch",
		Usage: "Batch-set EXIF date-time and GPS metadata on images and videos",
		Commands: []*cli.Command{
			newRunCommand(),
			newVersionCommand(version, commit, buildTime),
		},
	}
}
