package config

import "github.com/urfave/cli/v3"

// ApplyCLIOverrides overrides YAML-derived config values with explicitly
// set CLI flags. Flags left unset never clobber the YAML value — only
// flags the user actually passed take precedence, per the project rule
// that CLI flags always override YAML config values.
func ApplyCLIOverrides(cfg *Config, cmd *cli.Command) {
	if cmd.IsSet("exiftool") {
		cfg.Exiftool.Path = cmd.String("exiftool")
	}
	if cmd.IsSet("timezone") {
		cfg.Timezone = cmd.String("timezone")
	}
	if cmd.IsSet("batch-size") {
		cfg.BatchSize = int(cmd.Int("batch-size"))
	}
	if cmd.IsSet("log") {
		cfg.Logging.File = cmd.String("log")
	}
	if cmd.IsSet("inherit-folder-date") {
		cfg.Inheritance.FolderDate = cmd.Bool("inherit-folder-date")
	}
	if cmd.IsSet("inherit-coordinates") {
		cfg.Inheritance.Coordinates = cmd.Bool("inherit-coordinates")
	}
	if cmd.IsSet("persist-mode") {
		cfg.PersistMode = cmd.String("persist-mode")
	}
	if cmd.IsSet("write-mode") {
		cfg.WriteMode = cmd.String("write-mode")
	}
	if cmd.IsSet("skip-complete-exif-folders") {
		cfg.SkipCompleteExifFolders = cmd.Bool("skip-complete-exif-folders")
	}
	if cmd.IsSet("date-drift-tolerance-days") {
		cfg.DateDriftToleranceDays = int(cmd.Int("date-drift-tolerance-days"))
	}
	if cmd.IsSet("folder-filter") {
		cfg.FolderFilter = cmd.String("folder-filter")
	}
}
