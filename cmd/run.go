package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/logging"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/scanner"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/ui"
)

func newRunCommand() *cli.Command {
	return &cli.Command{
		Name:      "run",
		Usage:     "Process a directory tree",
		ArgsUsage: "<path>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "config", Value: "exif-batch.yaml", Usage: "Path to YAML config file"},
			&cli.BoolFlag{Name: "dry-run", Usage: "Preview changes without writing EXIF data"},
			&cli.BoolFlag{Name: "non-interactive-change-everything", Usage: "Apply all inferred dates without prompts"},
			&cli.BoolFlag{Name: "safe-auto-mode", Usage: "Fully non-interactive. Writes GPS coordinates everywhere and sets undated files to the folder's date (only when it's a full yyyy-MM-dd, not year-only/year-month) before applying every other inferred date automatically, same as --non-interactive-change-everything, which it implies"},
			&cli.StringFlag{Name: "exiftool", Usage: "Path to exiftool binary"},
			&cli.IntFlag{Name: "batch-size", Usage: "Files per interactive batch"},
			&cli.StringFlag{Name: "timezone", Usage: "IANA timezone"},
			&cli.StringFlag{Name: "log", Usage: "Log file path"},
			&cli.BoolFlag{Name: "inherit-folder-date", Usage: "Let a resolved folder date cascade into subfolders with none of their own"},
			&cli.BoolFlag{Name: "inherit-coordinates", Usage: "Let a coordinate-hint.yaml cascade into subfolders with none of their own"},
			&cli.StringFlag{Name: "persist-mode", Usage: "Where to persist metadata: exif, sidecar, or both"},
			&cli.StringFlag{Name: "write-mode", Usage: "What to write: date, coordinates, or both"},
			&cli.BoolFlag{Name: "skip-complete-exif-folders", Usage: "Skip a folder entirely (no prompts, no writes) when every file already has a DateTimeOriginal"},
			&cli.IntFlag{Name: "date-drift-tolerance-days", Usage: "Max days a folder's own date may drift from its files' EXIF dates before skip-complete-exif-folders refuses to bypass it"},
			&cli.StringFlag{Name: "folder-filter", Usage: "Regex tested against each folder's full path; only matching folders are processed"},
		},
		Action: runAction,
	}
}

func runAction(ctx context.Context, cmd *cli.Command) error {
	root := cmd.Args().First()
	if root == "" {
		return fmt.Errorf("missing required argument: <path>")
	}

	configPath := cmd.String("config")
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	config.ApplyCLIOverrides(cfg, cmd)
	if err := config.Validate(cfg); err != nil {
		return err
	}

	dryRun := cmd.Bool("dry-run")
	safeAutoMode := cmd.Bool("safe-auto-mode")
	// "auto" in --safe-auto-mode means no user interaction, full stop —
	// it implies non-interactive on its own rather than requiring
	// --non-interactive-change-everything to be passed alongside it.
	nonInteractive := cmd.Bool("non-interactive-change-everything") || safeAutoMode
	printEffectiveConfig(root, configPath, cfg, dryRun, nonInteractive, safeAutoMode)

	if err := checkExiftoolAvailable(cfg.Exiftool.Path); err != nil {
		return err
	}

	logger, closeLog, err := logging.New(cfg.Logging.File, cfg.Logging.Level)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}
	defer closeLog()

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return err
	}

	patterns, err := dateresolver.CompilePatterns(cfg.DatePatterns)
	if err != nil {
		return err
	}

	runner := exif.NewExecRunner(cfg.Exiftool.Path)
	reader := exif.NewReader(runner)
	writer := exif.NewWriter(runner)

	var folderFilter *regexp.Regexp
	if cfg.FolderFilter != "" {
		// config.Validate (called above, both inside config.Load and again
		// after ApplyCLIOverrides) already rejected an uncompilable regex,
		// so this is guaranteed to succeed.
		folderFilter = regexp.MustCompile(cfg.FolderFilter)
	}

	sc := scanner.New(cfg, patterns, loc, reader, folderFilter)
	folders, err := sc.Walk(root)
	if err != nil {
		return err
	}

	uiIO := ui.New(os.Stdin, os.Stdout)
	if !nonInteractive {
		uiIO.PrintLegend()
	}

	p := newPipeline(cfg, writer, logger, uiIO, loc, dryRun, nonInteractive, safeAutoMode)

	if err := p.run(folders); err != nil && err != errQuit {
		return err
	}
	return nil
}

// printEffectiveConfig prints the fully resolved configuration (YAML
// merged with CLI overrides) to stdout at startup, so the user can
// visually confirm what was actually read before any processing happens.
func printEffectiveConfig(root, configPath string, cfg *config.Config, dryRun, nonInteractive, safeAutoMode bool) {
	fmt.Println("exif-batch starting with:")
	fmt.Printf("  path:                %s\n", root)
	fmt.Printf("  config file:         %s\n", configPath)
	fmt.Printf("  exiftool:            %s\n", cfg.Exiftool.Path)
	fmt.Printf("  timezone:            %s\n", cfg.Timezone)
	fmt.Printf("  batch_size:          %d\n", cfg.BatchSize)
	fmt.Printf("  dry_run:             %t\n", dryRun)
	fmt.Printf("  non_interactive:     %t\n", nonInteractive)
	fmt.Printf("  safe_auto_mode:      %t\n", safeAutoMode)
	fmt.Printf("  inherit_folder_date: %t\n", cfg.Inheritance.FolderDate)
	fmt.Printf("  inherit_coordinates: %t\n", cfg.Inheritance.Coordinates)
	fmt.Printf("  persist_mode:        %s\n", cfg.PersistMode)
	fmt.Printf("  write_mode:          %s\n", cfg.WriteMode)
	fmt.Printf("  skip_complete_exif_folders: %t\n", cfg.SkipCompleteExifFolders)
	fmt.Printf("  date_drift_tolerance_days: %d\n", cfg.DateDriftToleranceDays)
	fmt.Printf("  folder_filter:       %q\n", cfg.FolderFilter)
	fmt.Printf("  log file:            %s\n", cfg.Logging.File)
	fmt.Printf("  log level:           %s\n", cfg.Logging.Level)
	fmt.Println()
}

// checkExiftoolAvailable fails fast with a clear message if the configured
// exiftool binary can't be found, per docs/IMPLEMENTATION.md's edge case
// "exiftool not found: Fatal error, exit with message".
func checkExiftoolAvailable(path string) error {
	if filepath.IsAbs(path) || strings.ContainsAny(path, `/\`) {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("exiftool not found at %q: %w", path, err)
		}
		return nil
	}
	if _, err := exec.LookPath(path); err != nil {
		return fmt.Errorf("exiftool not found on PATH (%q): %w", path, err)
	}
	return nil
}
