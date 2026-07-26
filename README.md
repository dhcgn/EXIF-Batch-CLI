# EXIF Batch

A cross-platform CLI tool to batch-set EXIF date-time and GPS metadata on images and videos. It infers dates from folder names, file names, and Unix timestamps, and writes them via [exiftool](https://exiftool.org/).

## Installation

Download the latest release for your platform from the [Releases](https://github.com/dhcgn/EXIF-Batch-CLI/releases) page.

| Platform       | Binary                    |
|----------------|---------------------------|
| Windows x64    | `exif-batch-windows-amd64.exe` |
| Linux x64      | `exif-batch-linux-amd64`       |
| macOS x64      | `exif-batch-darwin-amd64`      |
| macOS ARM (M1+)| `exif-batch-darwin-arm64`      |

### Prerequisites

- [exiftool](https://exiftool.org/) must be installed and accessible (or configured via `exiftool.path` in the config file).

## Quick Start

```bash
# Process a folder interactively (default)
exif-batch run /path/to/photos

# Dry run — preview changes without writing
exif-batch run /path/to/photos --dry-run

# Use a specific config file
exif-batch run /path/to/photos --config my-config.yaml

# Non-interactive — apply all inferred dates without prompts
exif-batch run /path/to/photos --non-interactive-change-everything

# Safe-auto-mode — only the two "obviously safe" auto-writes, no prompts;
# anything less certain still goes through the normal interactive flow
exif-batch run /path/to/photos --safe-auto-mode

# Print version
exif-batch version
```

## Configuration

EXIF Batch is configured via a YAML file. By default it looks for `exif-batch.yaml` in the current working directory. Use `--config` to specify a different path.

CLI flags override YAML config values.

See [`exif-batch.example.yaml`](exif-batch.example.yaml) for a full annotated example.

### Key Configuration Options

| Key | Default | Description |
|-----|---------|-------------|
| `exiftool.path` | `exiftool` (on PATH) | Path to the exiftool binary |
| `timezone` | `Europe/Berlin` | IANA timezone for dates without timezone info |
| `batch_size` | `10` | Number of files shown per interactive batch |
| `logging.file` | `exif-batch.log` (next to binary) | Structured JSON log file path |
| `logging.level` | `info` | Log verbosity: `debug`, `info`, `warn`, `error` |
| `date_patterns` | (built-in set) | Ordered list of regex patterns for date extraction |
| `supported_extensions` | `.jpg`, `.jpeg`, `.png`, ... | File extensions to process |
| `unix_timestamp.min_epoch` | `946684800` (2000-01-01) | Minimum valid Unix timestamp (seconds) |
| `unix_timestamp.max_epoch` | `2524608000` (2050-01-01) | Maximum valid Unix timestamp (seconds) |
| `inheritance.folder_date` | `false` | Let a resolved folder date cascade into subfolders with none of their own |
| `inheritance.coordinates` | `false` | Let a `coordinate-hint.yaml` cascade into subfolders with none of their own |
| `persist_mode` | `exif` | Where to write metadata: `exif`, `sidecar`, or `both` |
| `write_mode` | `both` | What to write: `date`, `coordinates`, or `both` |
| `skip_complete_exif_folders` | `false` | Skip a folder entirely (no prompts, no writes) when every file already has a date-taken (EXIF) |
| `date_drift_tolerance_days` | `1` | Max days a folder's own date may drift from its files' EXIF dates before `skip_complete_exif_folders` refuses to bypass it |
| `folder_filter` | `""` (no filter) | Regex tested against each folder's full path; only matching folders are processed |

## How It Works

### Date Resolution Priority

When determining which date to write, the following priority applies (highest first):

1. **Existing EXIF date** — if the file already has `DateTimeOriginal`, it is kept unless the user explicitly overrides.
2. **Sibling match** — another file in the same folder that shares the same leading name prefix (e.g. `IMG_2038` from both `IMG_2038.tif` and `IMG_2038_bearbeitet-1.JPG`) is almost always the same photo in a different derivative/export/scan; if it already has EXIF, reuse its date exactly rather than guess independently from this file's own name.
3. **File name (strong patterns)** — parsed using configurable regex patterns or detected as a Unix timestamp. The weak year-only pattern (a bare 4-digit number, e.g. `IMG_2038` misread as the year 2038) is held back — see step 6.
4. **Folder name** — parsed using the same pattern set.
5. **Inherited folder date** — an ancestor folder's date, only if `inheritance.folder_date: true`.
6. **Neighbor interpolation** — only when the folder itself has no date: if the nearest files immediately *before and after* this one (in sorted filename order) both already have a resolved date, use the midpoint between them. Requires both sides — a file with a dated neighbor on only one side falls through to step 8 instead, since unrelated naming schemes can otherwise sort next to each other with no real temporal relationship.
7. **File name (year-only)** — the weak fallback held back from step 3, tried now as a last-ditch filename guess before giving up on a specific date entirely.
8. **Average** — the folder's average file date, when files have mixed dates and no better source applies (see Folder Statistics below).

### Date Parsing

The tool tries to match file and folder names against an ordered list of date patterns defined in the YAML config. The first matching pattern wins.

**Examples of recognized formats:**

| Input | Parsed As |
|-------|-----------|
| `2019-03-01 Lakeside` | 2019-03-01 |
| `VID_20190301_192045.mp4` | 2019-03-01 19:20:45 |
| `20140920_155123.jpg` | 2014-09-20 15:51:23 |
| `2009-06-11 11.13.25.jpg` | 2009-06-11 11:13:25 |
| `11-13-2018 12-18-17_039.jpg` | 2018-11-13 12:18:17 |
| `seaside-1-2-05 032.jpg` | 2005-02-01 |
| `Laundry Shop-6.8.04 001.jpg` | 2004-08-06 |
| `1490631254191.jpg` | 2017-03-27 18:14:14 (Unix ms) |
| `1994_Camping` | 1994-01-01 (year only) |
| `1981_11 Farmhouse` | 1981-11-01 (year + month, underscore-separated) |

**Two-digit year handling:** `00–20` → `2000–2020`, `21–99` → `1921–1999`. A log hint is always emitted when approximating.

**Unix timestamps:** Both 10-digit (seconds) and 13-digit (milliseconds) filenames are recognized. Validated against configurable min/max epoch range to avoid false positives.

### GPS Coordinates

Place a `coordinate-hint.yaml` file in any folder to set GPS metadata on all files in that folder:

```yaml
latitude: 12.3456
longitude: 65.4321
```

Coordinates apply only to the folder containing the file by default. Set `inheritance.coordinates: true` (or `--inherit-coordinates`) to let a hint cascade into subfolders that have no `coordinate-hint.yaml` of their own.

GPS coordinates are written to **every** file in the folder, regardless of whether that file's date is being changed — including files that already have their own EXIF date-taken and are otherwise left untouched (source `EXIF`, action `SKIP` in the batch table). That "skip" only ever applied to the date; the coordinate write happens independently, as long as `write_mode` includes coordinates.

### Metadata Inheritance

By default, a folder's resolved date and `coordinate-hint.yaml` apply **only** to that folder — a subfolder with no date in its own name and no dated files falls back to no date at all (or the folder's file-date average, per Folder Statistics). Two config options change this:

```yaml
inheritance:
  folder_date: false    # true: cascade a resolved folder date into subfolders with none of their own
  coordinates: false    # true: cascade a coordinate-hint.yaml into subfolders with none of their own
```

Also available as CLI flags: `--inherit-folder-date`, `--inherit-coordinates`. An inherited date shows as source `FD*` (vs `FD` for the folder's own date) in the interactive table and as `folder_inherited` in the log.

### Persist & Write Modes

Two more independent options control *where* and *what* gets written:

| Key | Values | Description |
|-----|--------|-------------|
| `persist_mode` | `exif` (default), `sidecar`, `both` | `exif` writes into the file's own tags via `exiftool -overwrite_original`; `sidecar` writes an XMP sidecar file (`<file>.xmp`) next to the original and leaves it untouched; `both` does both. |
| `write_mode` | `date`, `coordinates`, `both` (default) | `date` writes only the date-time tags; `coordinates` writes only GPS tags (files with no resolved coordinate get nothing); `both` writes everything resolved. |

CLI equivalents: `--persist-mode <exif\|sidecar\|both>`, `--write-mode <date\|coordinates\|both>`.

### EXIF Tags Written

Date tags:
- `DateTimeOriginal`
- `CreateDate`
- `ModifyDate`

GPS tags (when `coordinate-hint.yaml` is present):
- `GPSLatitude` / `GPSLatitudeRef`
- `GPSLongitude` / `GPSLongitudeRef`

### Conflict & Warning Scenarios

| Scenario | Behavior |
|----------|----------|
| File has EXIF, filename has different date | Keep EXIF (priority 1), log info |
| Filename date differs from folder date | Warn user, ask which to use |
| Only year known (folder or file) | Set to January 1st 00:00:00, log hint |
| Two-digit year in name | Approximate using threshold rule, log hint |
| Mixed date formats in one folder | Each file parsed independently, statistics shown |
| Folder has no date, files have mixed dates | Compute and display min/max/avg statistics |

### Folder Statistics

When a folder has no date in its name but contains files with mixed dates:

```
Folder: Mixed Dates
Date range: 2014-12-28 → 2015-08-09 (224 days)
Offset (±10%): ±22 days

Min cluster (2014-12-28 ± 22d): 1 file
Max cluster (2015-08-09 ± 22d): 1 file
Avg cluster (2015-04-19 ± 22d): 0 files

Files without date: 1 (IMG_1502.JPG)
→ Proposed: 2015-04-19 (average)
```

The offset is calculated as 10% of the total days between the earliest and latest file date.

## Interactive Mode

Files are presented in configurable batches (default: 10):

```
Folder: 2019-03-01 Lakeside (folder date: 2019-03-01, GPS: 12.3456, 65.4321)
──────────────────────────────────────────────────────────────────────────
 #  File                        Existing EXIF    Proposed Date        Source     GPS  Action
 1  VID_20190301_192045.mp4     —                2019-03-01 19:20:45  FileName   SET  SET
 2  IMG_0042.JPG                2019-03-01 18:…  (keep)               EXIF       SET  SKIP
 3  photo.jpg                   —                2019-03-01 00:00:00  Folder     SET  SET

[A]ccept batch | [S]kip batch | [F]ile-by-file | [O]verride batch | [D]folder date batch | [X]Skip folder | [Q]uit
>
```

The `GPS` column reflects the folder as a whole (there's a `coordinate-hint.yaml`, own or inherited, and `write_mode` includes coordinates), not each file individually — it's `SET` for every row when a coordinate will be applied this run, `—` when there's nothing to write. This is deliberately separate from the date `Action` column: row 2's date is `SKIP` (existing EXIF is kept), but its GPS is still `SET` — coordinates are written to a file regardless of whether its date changes.

In file-by-file mode:
```
VID_20190301_192045.mp4 → 2019-03-01 19:20:45 (from filename)
[Y]es | [N]o | [D]folder date | [E]dit date manually | [X]Skip folder | [Q]uit
>
```

`[A]ccept batch`, `[S]kip batch`, `[O]verride batch`, and `[D]folder date batch` apply only to the batch of files just printed above the prompt — a folder with more files than `batch_size` shows another batch prompt afterward. `[X]Skip folder` is available at every prompt (batch menu, file-by-file, and existing-EXIF) and is the one that abandons the *whole rest of the current folder* (all remaining batches), moving on to the next one; `[Q]uit` stops the whole program instead. `[D]folder date` (file-by-file) writes the folder's own date for that one file specifically, regardless of what's currently proposed — a shortcut for when the filename's date is known to be wrong (e.g. a scan date) without retyping it via `[E]dit`. `[D]folder date batch` is the same idea for a whole batch at once — useful when every file's proposed date came from the filename but the folder's own date is the one you actually want, without switching to file-by-file just to hit `[D]` N times. A short legend explaining all of this is printed once at startup, before the first folder is shown.

### Skipping Folders That Are Already Fully Tagged

Set `skip_complete_exif_folders: true` (or pass `--skip-complete-exif-folders`) to bypass a folder entirely — no prompts, no writes — whenever every file in it already has a date-taken. Useful for re-running the tool over an archive that's already partly processed. A console line and an INFO log entry (`folder_already_tagged`) record which folders were skipped this way.

The folder is **not** auto-skipped this way — it falls through to normal processing instead — when either of these hold:

**1. The folder's own date drifts too far from its files' EXIF dates.** If its own resolved date (from the folder name, or inherited) drifts more than `date_drift_tolerance_days` (default `1`) from the range of its files' existing EXIF dates, that's suspicious — either the folder was misnamed, or its files carry EXIF from a different shoot/scan than the folder name suggests. A `WARNING` line is printed and a `folder_date_out_of_range` WARN log entry is recorded, including a ready-to-use `--folder-filter` value to rerun scoped to just that one folder:

```
Folder: D:\Photos\1982_02_01 Countryside - NOT auto-skipped despite every file already having a date-taken: folder date 1982-02-01 differs from its files' existing EXIF dates by 9682 day(s) (tolerance: 1) — rerun scoped to just this folder with: --folder-filter "^D:\\Photos\\1982_02_01 Countryside$"
```

Small drift (within tolerance — e.g. a folder dated by day while its scans carry a specific timestamp on that same day) is still auto-skipped silently, no warning.

**2. The folder has a pending `coordinate-hint.yaml`.** If it has a resolved coordinate (own or inherited) and `write_mode` includes coordinates, the folder isn't auto-skipped either — there's no cheap way to tell whether every file's GPS tags already match the hint (the EXIF reader only reads back dates, not GPS), so the folder is processed normally to make sure the coordinate actually gets applied. Logged as `folder_pending_coordinates` (WARN).

### Filtering Which Folders Run

Set `folder_filter: "<regex>"` (or pass `--folder-filter <regex>`) to restrict processing to folders whose full path matches a Go regex (RE2, unanchored/partial match, same style as `date_patterns`). Matches one folder (anchor it with `^...$` and escape regex metacharacters, e.g. via the value a `folder_date_out_of_range` warning suggests) or many (e.g. `folder_filter: "2019-03"` for every folder whose path contains that substring). Non-matching folders are still walked internally — so folder-date/coordinate inheritance into their subfolders keeps working — but are never shown, prompted for, or written to.

### Safe-Auto-Mode

Pass `--safe-auto-mode` for a fully non-interactive run (it implies `--non-interactive-change-everything` — "auto" means no user interaction, full stop) that gives two specific, essentially-always-correct changes priority over the normal inferred-date logic:

1. **GPS coordinates, everywhere.** If a folder has a resolved coordinate (own or inherited `coordinate-hint.yaml`) and `write_mode` includes coordinates, it's written to every file in the folder — regardless of that file's date status.
2. **The folder's own date, on undated files only — but only when it's a genuine, full `yyyy-MM-dd` date.** A file with no existing EXIF gets the *folder's* date (never a filename/sibling guess, and never a date it has to infer) — but only in a folder whose own name resolved to a complete, non-guessed day-precision date (e.g. `2019-03-01 Lakeside`). A folder named just a year (`1994`) or year-month (`1981_11`) doesn't qualify — those files fall through to rule 3 below instead.

Anything not covered by these two rules — a folder with no full date, or a file that already has EXIF and no coordinate to add — still gets fully auto-applied, exactly like plain `--non-interactive-change-everything` (every inferred date, including weaker guesses like a whole-folder average or a bare year read from a filename). `--safe-auto-mode` only changes *how* the safe cases are handled; it never leaves anything for a prompt. A console line reports what the safe rules did per folder, e.g.:

```
Folder: 2019-03-01 Lakeside - safe-auto-mode: set date on 3 file(s), wrote GPS to 5 file(s)
```

## CLI Reference

```
Usage:
  exif-batch run <path> [flags]

Flags:
      --config string       Path to YAML config file (default: exif-batch.yaml)
      --dry-run             Preview changes without writing EXIF data
      --non-interactive-change-everything
                            Apply all inferred dates without prompts
      --safe-auto-mode      Fully non-interactive (implies --non-interactive-change-everything): GPS everywhere and undated files get a full yyyy-MM-dd folder date; everything else is auto-applied same as that flag
      --exiftool string     Path to exiftool binary
      --batch-size int      Files per interactive batch (default: 10)
      --timezone string     IANA timezone (default: from config)
      --log string          Log file path (default: from config)
      --inherit-folder-date Let a resolved folder date cascade into subfolders with none of their own
      --inherit-coordinates Let a coordinate-hint.yaml cascade into subfolders with none of their own
      --persist-mode string Where to persist metadata: exif, sidecar, or both (default: from config)
      --write-mode string   What to write: date, coordinates, or both (default: from config)
      --skip-complete-exif-folders
                            Skip a folder entirely when every file already has a date-taken
      --date-drift-tolerance-days int
                            Max days a folder's own date may drift from its files' EXIF dates before skip-complete-exif-folders refuses to bypass it (default: 1)
      --folder-filter string
                            Regex tested against each folder's full path; only matching folders are processed
  -h, --help                Help for run
```

```
Usage:
  exif-batch version

Output:
  exif-batch v1.2.0 (commit: abc1234, built: 2026-07-25T10:00:00Z)
```

## Logging

All operations are logged as structured JSON (Go `log/slog`) to a log file.

**Default location:** `exif-batch.log` next to the executable. Override via `logging.file` in YAML or `--log` CLI flag.

```json
{
  "time": "2026-07-25T14:30:00.000Z",
  "level": "INFO",
  "msg": "exif_written",
  "file": "2019-03-01 Lakeside/VID_20190301_192045.mp4",
  "source": "filename",
  "proposed_date": "2019-03-01T19:20:45",
  "existing_exif": null,
  "action": "set",
  "dry_run": false
}
```

## Dependencies

- [urfave/cli/v3](https://github.com/urfave/cli) — CLI framework (commands, flags)
- [spf13/viper](https://github.com/spf13/viper) — YAML config loading with CLI flag override
- [exiftool](https://exiftool.org/) — external binary for EXIF read/write

## Building from Source

### Prerequisites

- Go 1.22+
- PowerShell (for build script)

### Build

```powershell
# Build for current platform
go build -o exif-batch .

# Cross-platform build
./build.ps1
```

### Build with version info

```powershell
go build -ldflags "-X main.version=$(git describe --tags) -X main.commit=$(git rev-parse --short HEAD) -X main.buildTime=$(Get-Date -Format o)" -o exif-batch .
```

## Documentation

- [Architecture](docs/ARCHITECTURE.md) — system design, components, data flow
- [Implementation Details](docs/IMPLEMENTATION.md) — use cases, date parsing rules, edge cases
- `prod-data/` (gitignored, not in version control) — real-world folder listing used as realistic test fixture data; see [`scripts/Export-FolderStructure.ps1`](scripts/Export-FolderStructure.ps1)

## License

MIT