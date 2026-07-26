# Architecture — EXIF Batch

## Overview

EXIF Batch is a cross-platform Go CLI application that recursively walks a directory tree, infers date-time metadata from folder names, file names, and Unix timestamps, and writes EXIF tags to image and video files via an external `exiftool` binary.

```
┌──────────────────────────────────────────────────────────┐
│                        CLI Layer                         │
│         (urfave/cli commands, flags, args)                │
└──────────────┬───────────────────────────┬───────────────┘
               │                           │
       ┌───────▼────────┐         ┌────────▼────────┐
       │  Config Loader │         │   Logger Setup   │
       │  (YAML + CLI)  │         │  (slog / JSON)   │
       └───────┬────────┘         └────────┬────────┘
               │                           │
       ┌───────▼───────────────────────────▼───────────┐
       │                  Scanner                       │
       │         (recursive directory walker)            │
       └───────┬──────────────────────────┬────────────┘
               │                          │
    ┌──────────▼──────────┐    ┌──────────▼──────────────┐
    │   Date Resolver     │    │   Coordinate Resolver    │
    │  (folder → file →   │    │  (coordinate-hint.yaml)  │
    │   pattern matching) │    │                          │
    └──────────┬──────────┘    └──────────┬──────────────┘
               │                          │
       ┌───────▼──────────────────────────▼────────────┐
       │              EXIF Engine                       │
       │     (read existing / decide / write)           │
       │         wraps external exiftool                │
       └───────┬───────────────────────────────────────┘
               │
       ┌───────▼───────────────────────────────────────┐
       │           Interactive UI                       │
       │  (batch display, per-file prompts, stats)      │
       └───────────────────────────────────────────────┘
```

## Components

### 1. CLI Layer (`cmd/`)

Built with **urfave/cli/v3** + **spf13/viper** (config binding). Provides:

| Command / Flag                        | Description                                              |
|---------------------------------------|----------------------------------------------------------|
| `exif-batch run <path>`               | Main command — process a directory tree                   |
| `--config <file>`                     | Path to YAML config (default: `exif-batch.yaml` in CWD)  |
| `--dry-run`                           | Preview changes without writing                          |
| `--non-interactive-change-everything` | Skip all prompts, apply every inferred date              |
| `--safe-auto-mode`                    | Implies `--non-interactive-change-everything`; additionally writes GPS everywhere and sets undated files to a full yyyy-MM-dd folder date ahead of the rest of the auto-apply |
| `--log <file>`                        | Override log file path                                   |
| `--exiftool <path>`                   | Override exiftool binary path                            |
| `--batch-size <n>`                    | Override batch size (default 10)                         |
| `--timezone <tz>`                     | Override timezone (e.g. `Europe/Berlin`)                 |
| `--inherit-folder-date`               | Let a resolved folder date cascade into subfolders with none of their own |
| `--inherit-coordinates`               | Let a coordinate-hint.yaml cascade into subfolders with none of their own |
| `--persist-mode <exif\|sidecar\|both>` | Where to persist metadata                                |
| `--write-mode <date\|coordinates\|both>` | What metadata to write                                 |
| `--skip-complete-exif-folders`        | Skip a folder entirely when every file already has a date-taken |
| `--date-drift-tolerance-days <n>`     | Max days a folder's own date may drift from its files' EXIF dates before skip-complete-exif-folders refuses to bypass it (default 1) |
| `--folder-filter <regex>`             | Regex tested against each folder's full path; only matching folders are processed |
| `exif-batch version`                  | Print version, commit, build time                        |

CLI flags are defined via urfave/cli/v3. Viper reads the YAML config and binds CLI flag values on top, so CLI flags always override YAML values.

CLI flags override YAML config values.

At the start of `run`, the fully resolved configuration (YAML merged with CLI overrides) is printed to stdout (`cmd/run.go`'s `printEffectiveConfig`), so the user can visually confirm what was actually read before any folder is processed.

### 2. Config Loader (`internal/config/`)

Uses **spf13/viper** to read a YAML configuration file. Viper merges YAML defaults with CLI flag overrides (flags take precedence).

**Key config sections:**

- `exiftool.path` — path to exiftool binary
- `timezone` — IANA timezone for interpreting dates without timezone info
- `batch_size` — number of files shown per batch
- `logging.file` — log output file path
- `logging.level` — log level (debug, info, warn, error)
- `date_patterns` — ordered list of regex patterns with named capture groups
- `supported_extensions` — list of file extensions to process
- `unix_timestamp.min_epoch` / `max_epoch` — range for valid Unix timestamps
- `inheritance.folder_date` / `inheritance.coordinates` — let a resolved folder date / coordinate-hint cascade into subfolders with none of their own (default `false`)
- `persist_mode` — where to write metadata: `exif`, `sidecar`, or `both` (default `exif`)
- `write_mode` — what to write: `date`, `coordinates`, or `both` (default `both`)
- `skip_complete_exif_folders` — bypass a folder entirely (no prompts, no writes) when every file already has `DateTimeOriginal` (default `false`)
- `date_drift_tolerance_days` — max days a folder's own date may drift from its files' EXIF dates before `skip_complete_exif_folders` refuses to bypass it (default `1`)
- `folder_filter` — Go regex (RE2, partial/unanchored match like `date_patterns`) tested against each folder's full path; only matching folders are processed (default `""`, no filter)

### 3. Scanner (`internal/scanner/`)

Recursively walks the target directory tree **top-down** (parent before children — required so inheritance can thread a resolved date/coordinate down to subfolders).

Per directory:
1. Parse the folder name for a date-time (using date patterns from config).
2. If it found none and `inheritance.folder_date` is enabled, fall back to the nearest ancestor's resolved date.
3. Check for a `coordinate-hint.yaml` file → load GPS coordinates (with the same inheritance fallback for `inheritance.coordinates`).
4. Collect all files with supported extensions and resolve each one's proposed date via `resolveFiles`, a multi-pass sweep over the folder's file list per the priority order below (later passes only touch files still unresolved by every earlier one — sibling matching and neighbor interpolation both need to see other files' already-resolved dates, which a single per-file switch can't do).
5. If the folder has no date of its own (own or inherited) but at least one file does, compute folder statistics (min/max/avg/clusters) and give any still-undated files the average as their proposal.
6. If `folder_filter` is set and this folder's path doesn't match, it's still walked (steps 1-5 all still happen, so a matching descendant can inherit correctly) but its `FolderContext` is **not** sent on the output channel — the pipeline never sees, prompts for, or writes to it.

Batching into groups of `batch_size` is a UI-layer concern (see below), not the scanner's.

**Output:** A channel of `FolderContext` structs:

```go
type FolderContext struct {
    Path                 string
    FolderDate           *dateresolver.ResolvedDate
    FolderDateInherited  bool
    Coordinates          *coordinates.GPSCoordinate
    CoordinatesInherited bool
    Files                []FileEntry
    Warnings             []dateresolver.Warning
    Stats                *dateresolver.FolderStats // set when folder has no date but files do (UC-11/UC-12)
    Err                  error                     // set if the folder itself couldn't be read; walk continues with siblings
}

type FileEntry struct {
    Path         string
    ExistingEXIF *exif.EXIFData
    FileNameDate *dateresolver.ResolvedDate
    ProposedDate *dateresolver.ResolvedDate // the winning date after priority resolution, nil if none found
    Warnings     []dateresolver.Warning
}
```

`ProposedDate.Source` is a `DateSource` enum: `EXIF`, `FileName`, `FolderName`, `FolderInherited`, `UnixTimestamp`, `Average`, `Manual`, `Sibling`, or `Neighbor`.

### 4. Date Resolver (`internal/dateresolver/`)

Responsible for extracting and resolving dates. This is the core logic component.

#### Priority Order (highest to lowest)

1. **Existing EXIF date-time** in the file (`DateTimeOriginal`)
2. **Sibling match** — another file in the same folder sharing the same leading name prefix (e.g. `IMG_2038` from both `IMG_2038.tif` and `IMG_2038_bearbeitet-1.JPG`, grouped by regex `^\D*\d+` against the extension-less stem) that already resolved via its own EXIF — reused exactly, rather than guessing independently from this file's own name
3. **File name** date-time — every pattern except the held-back year-only one, plus Unix timestamp detection
4. **Folder name** date-time (the folder's own name)
5. **Inherited folder date-time** — an ancestor folder's date, only if `inheritance.folder_date` is enabled
6. **Neighbor interpolation** — only reached when the folder has no date of its own: the midpoint between the nearest dated files immediately before AND after this one in sorted filename order, when both sides have one. A one-sided dated neighbor does not count (unrelated naming schemes can otherwise sort adjacently with no real temporal relationship) — falls through to step 7 instead
7. **File name (year-only)** — the weakest filename signal (a bare 4-digit number, e.g. misreading `IMG_2038` as the year 2038), held back until every other per-file/per-sequence signal has had a chance
8. **Average** — the folder's file-date average, when no better source applies (Folder Statistics, below)

`internal/dateresolver.ResolveFileNameStrong` / `ResolveFileNameYearOnly` split what used to be one `ResolveFileName` call, so `internal/scanner`'s `resolveFiles` can interleave sibling/folder/neighbor resolution between the strong and year-only filename passes (steps 3 and 7 above).

Coordinates follow the same shape: a folder's own `coordinate-hint.yaml` wins; an ancestor's hint is used only if `inheritance.coordinates` is enabled; otherwise no coordinates are set.

#### Pattern Matching

Date patterns are defined in the YAML config as an ordered list. Each pattern is a named regex with capture groups (`year`, `month`, `day`, `hour`, `minute`, `second`).

The resolver tries patterns top-to-bottom and uses the first match.

#### Two-Digit Year Resolution

- `00–20` → `2000–2020`
- `21–99` → `1921–1999`
- Always emit a log hint: *"Approximated two-digit year '87' as 1987"*

#### Year-Only Dates

When only a year is found (e.g. folder `1994_Camping`), set to **January 1st, 00:00:00** of that year.

#### Unix Timestamp Detection

- **13 digits** → milliseconds since epoch
- **10 digits** → seconds since epoch
- Validated against `unix_timestamp.min_epoch` / `max_epoch` from config to avoid false positives (e.g., file `103_0335.JPG` should NOT be treated as a timestamp).

#### Conflict Detection & Warnings

| Scenario | Action |
|----------|--------|
| File has EXIF, filename has different date | Log info, keep EXIF (priority 1) |
| Filename date outside folder date range | Warn user: *"File date 2017-03-27 differs from folder date 2017-02-22"* |
| Folder has no date, files have mixed dates | Compute statistics (see below) |

#### Folder Statistics (Use Case 9)

When a folder has no date in its name but files have mixed dates:

1. Compute **min**, **max**, **average** of all file dates in the folder.
2. Compute **offset** = `0.10 × (max_date - min_date)` in days.
3. Define clusters:
   - **Min cluster**: files within `[min, min + offset]`
   - **Max cluster**: files within `[max - offset, max]`
   - **Avg cluster**: files within `[avg - offset, avg + offset]`
4. Display statistics to the user:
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
5. Files without any date source get the **average** date as proposal.

### 5. Coordinate Resolver (`internal/coordinates/`)

Looks for `coordinate-hint.yaml` in each folder (non-recursive — applies only to the folder it's in, not subfolders).

```yaml
# coordinate-hint.yaml
latitude: 12.3456
longitude: 65.4321
```

If present, GPS coordinates are written to all files in that folder — including files whose date is left untouched because they already have their own EXIF date-taken (`cmd/pipeline.go`'s `writeCoordinatesOnly`, called from `applyFile`'s `actSkip`/no-alternative-to-override branches). Coordinates are not conditional on a date write happening.

### 6. EXIF Engine (`internal/exif/`)

Wraps the external `exiftool` binary behind a small `Runner` interface
(`Run(args []string) ([]byte, error)`) so `Reader`/`Writer` can be
unit-tested against a fake without a real `exiftool` installation; a real
`execRunner` shells out via `exec.Command` with an argument slice (never an
assembled shell string, so file names can never be interpreted as shell
syntax).

**Read operations (`reader.go`):**
- Read `DateTimeOriginal`, `CreateDate`, `ModifyDate`, `GPSLatitude`, `GPSLongitude` (`-n` for numeric GPS output)
- Batch-read via one `exiftool -json <folder>` call per folder (non-recursive — the scanner already walks subfolders itself and calls this once per folder it visits, so a recursive `-r` read would redundantly re-read nested files)

**Write operations (`writer.go`):**
- Write all three date tags: `DateTimeOriginal`, `CreateDate`, `ModifyDate`
- Write GPS tags if coordinates are available
- `Apply(file, tags, persistMode, writeMode, dryRun)` filters tags by `write_mode` first, then dispatches per `persist_mode`:
  - `exif` — write into the file's own tags via `-overwrite_original` (no backup files)
  - `sidecar` — write an XMP sidecar (`<file>.xmp`); created via `exiftool -o sidecar.xmp <src>` if it doesn't exist yet (tag overrides applied in the same pass), or updated in place via `-overwrite_original` if it does. The original file is never touched.
  - `both` — do both
- In `--dry-run` mode: log what would be written, never invoke the runner

**Supported file types** (configurable in YAML, defaults):
- Images: `.jpg`, `.jpeg`, `.tiff`, `.tif`, `.png`, `.heic`, `.heif`, `.webp`, `.dng`, `.cr2`, `.cr3`, `.nef`, `.arw`, `.orf`, `.rw2`, `.pef`, `.srw`
- Video: `.mp4`, `.mov`, `.avi`, `.mkv`, `.m4v`, `.3gp`, `.mts`, `.m2ts`

Files with unsupported extensions are silently skipped.

### 7. Interactive UI (`internal/ui/`)

Two modes of operation:

#### Interactive Mode (default)

Per folder:
1. Print folder path and resolved folder date (if any).
2. Print folder statistics if applicable.
3. Print batch of N files with columns:

```
Folder: 2019-03-01 Lakeside (folder date: 2019-03-01, GPS: 12.3456, 65.4321)
──────────────────────────────────────────────────────────────────────────
 #  File                        Existing EXIF    Proposed Date        Source     GPS  Action
 1  VID_20190301_192045.mp4     —                2019-03-01 19:20:45  FileName   SET  SET
 2  IMG_0042.JPG                2019-03-01 18:… (keep)               EXIF       SET  SKIP
 3  photo.jpg                   —                2019-03-01 00:00:00  Folder     SET  SET

[A]ccept batch | [S]kip batch | [F]ile-by-file | [O]verride batch (set even if EXIF exists) | [D]folder date batch | [X]Skip folder | [Q]uit
>
```

`GPS` reflects the folder as a whole (`fc.Coordinates != nil` and `write_mode` includes coordinates), computed once per batch via `folderHasPendingCoordinates` and passed into `ui.FormatBatchTable` — not per-file, since the EXIF reader doesn't read back each file's existing GPS tags to compare. It's deliberately a separate column from the date `Action`: a row can be `GPS: SET` and `Action: SKIP` at the same time (row 2) — the coordinate write is independent of whether the date changes.

4. In file-by-file mode, prompt per file:
```
VID_20190301_192045.mp4 → 2019-03-01 19:20:45 (from filename)
[Y]es | [N]o | [D]folder date | [E]dit date manually | [X]Skip folder | [Q]uit
>
```

Key distinction in prompts:
- **SET**: file has no EXIF → propose writing
- **OVERRIDE**: file has EXIF but user chose to override → warn clearly
- **SKIP**: file already has EXIF, keep it. The date is left alone, but this is a date-only decision — GPS coordinates (if the folder has a resolved one and `write_mode` includes coordinates) are still written to the file via `writeCoordinatesOnly`, independent of the skip
- **[A]/[S]/[O]/[D] scope**: apply only to the batch of files just printed above the prompt — a folder with more files than `batch_size` shows another batch prompt afterward. This is deliberately named "batch" (not "all") to avoid the ambiguity of whether it meant the whole folder.
- **[D]folder date** (file-by-file): writes the folder's own resolved date for this one file specifically, regardless of the currently proposed source — a shortcut for when the filename's date is known to be wrong. Re-prompts the same file in place if the folder has no date to use, rather than falling through silently.
- **[D]folder date batch** (batch menu): the batch-level equivalent — writes the folder's date to every file in the batch in one step, instead of requiring `[F]ile-by-file` plus `[D]` per file. Applies even to files that already have EXIF (logged as an override for those). If the folder has no resolved date, prints a message and does nothing (no re-prompt at the batch level, unlike the file-by-file `[D]`).
- **[X]Skip folder**: available at every prompt (batch menu, file-by-file, existing-EXIF); abandons only the rest of the current folder (all remaining batches) and moves to the next one, unlike `[Q]uit` which stops the whole program (`cmd/pipeline.go`'s `errSkipFolder` vs `errQuit`)
- `ui.PrintLegend()` prints a one-time explanation of every prompt option (batch scope included) at the very start of `run`, before the first folder is shown
- `skip_complete_exif_folders` / `--skip-complete-exif-folders`: bypasses a folder entirely (checked in `cmd/pipeline.go`'s `processFolder`, via `allFilesHaveExifDate`, **after** `applySafeAutoMode` has already run — see below, so anything it resolved counts toward "every file already has a date"/"nothing pending") when every file already has `DateTimeOriginal` — no prompts, no writes, logged at INFO as `folder_already_tagged`. Two checks can veto the bypass, falling through to normal processing instead of returning:
  - `folderDateDriftDays` computes how many days the folder's own resolved date (own or inherited) drifts from the min/max range of those files' existing EXIF dates (calendar-date comparison, not exact instant — see its doc comment). If that exceeds `date_drift_tolerance_days`, `folderDateDriftMessage` builds a WARN-level `folder_date_out_of_range` log entry (and console line) with a ready-to-use `--folder-filter "^<escaped path>$"` value for a targeted rerun.
  - `folderHasPendingCoordinates` reports true when the folder has a resolved coordinate and `write_mode` wants it written — logged as WARN `folder_pending_coordinates`. The EXIF reader doesn't read back existing GPS tags, so there's no cheap way to confirm every file already has the hint's coordinates baked in; erring on the side of processing normally ensures a fresh coordinate-hint.yaml actually reaches every file.
- `folder_filter` / `--folder-filter`: restricts which folders the pipeline ever sees (filtered at the scanner level — see Scanner section above)

#### Non-Interactive Mode (`--non-interactive-change-everything`)

- No prompts. Apply every proposed date (including overrides).
- Log every action to the structured log.

#### Safe-Auto-Mode (`--safe-auto-mode`)

`cmd/run.go`'s `runAction` computes `nonInteractive := cmd.Bool("non-interactive-change-everything") || safeAutoMode` — "auto" means no user interaction, full stop, so `--safe-auto-mode` implies non-interactive on its own rather than requiring both flags. `cmd/pipeline.go`'s `applySafeAutoMode` then runs once per folder, at the very top of `processFolder` (before the `skip_complete_exif_folders` check and before `applyBatch`), giving two specific cases priority over the rest of the normal (now-non-interactive) apply-everything flow:

- Writes GPS coordinates to **every** file in the folder (regardless of date status) whenever `folderHasPendingCoordinates` is true.
- Writes the folder's own date (never a filename/sibling/average-derived guess — always `folderDateAsResolved(fc)` specifically) to any file with no existing EXIF, but only when `fc.FolderDate.DayPrecision && !fc.FolderDate.Approximated` — a genuine `yyyy-MM-dd`, not a year-only or year-month folder name (see `internal/dateresolver.ResolvedDate.DayPrecision`).
- For each file it date-writes, it mutates `fc.Files[i].ExistingEXIF` and `.ProposedDate` (to `Source: SourceEXIF`) in place, so the rest of the (non-interactive) flow that runs afterward on the same `fc` correctly treats it as already-dated rather than re-deriving/re-applying a different guess on top.
- Sets `p.gpsHandledThisFolder = true` after writing GPS to everyone, so `writeResolvedDate`/`writeCoordinatesOnly` don't redundantly re-write GPS as the rest of the flow processes the same files afterward — this is a per-`processFolder`-call flag, reset to `false` at the top of every call.
- Anything it doesn't handle (a folder with no full date, or a file that already has EXIF with nothing to add beyond GPS) falls through to the normal non-interactive `applyBatch` path below — same as plain `--non-interactive-change-everything` would do for it.
- Prints one console line per folder when it did anything: `Folder: <path> - safe-auto-mode: set date on N file(s), wrote GPS to M file(s)`.

### 8. Logger (`internal/logging/`)

Uses Go's `log/slog` package with **structured JSON** output.

**Default location:** `exif-batch.log` next to the executable.  
**Override:** via `logging.file` in YAML or `--log` CLI flag.

Every processed file produces a log entry:

```json
{
  "time": "2026-07-25T14:30:00.000Z",
  "level": "INFO",
  "msg": "exif_written",
  "file": "/path/to/image.jpg",
  "source": "filename",
  "proposed_date": "2019-03-01T19:20:45",
  "existing_exif": null,
  "action": "set",
  "dry_run": false
}
```

Log levels:
- `DEBUG` — pattern matching attempts, config loading details
- `INFO` — every file processed (set, skip, override)
- `WARN` — date conflicts, two-digit year approximation, outlier files
- `ERROR` — exiftool failures, permission errors, unparseable files

## Data Flow

```mermaid
flowchart TD
    A[CLI Args + YAML Config] --> B[Config Loader]
    B --> C[Scanner: walk directory tree]
    C --> D{For each folder}
    D --> E[Parse folder name for date]
    D --> F[Load coordinate-hint.yaml]
    D --> G[List supported files]
    G --> H{For each file}
    H --> I[Read existing EXIF]
    H --> J[Parse filename for date/timestamp]
    I & J & E --> K[Date Resolver: apply priority]
    K --> L[Conflict detection & warnings]
    L --> M{Interactive?}
    M -->|Yes| N[UI: show batch, prompt user]
    M -->|No| O[Auto-apply all]
    N --> P{User decision}
    P -->|Accept| Q[EXIF Engine: write tags]
    P -->|Skip| R[Log: skipped]
    P -->|Edit| S[Manual date entry → write]
    O --> Q
    Q --> T[Log: written]
    F --> Q
```

## Build & Release

### Build Info Injection

At compile time, inject via `-ldflags`:
- `version` — from latest git tag
- `commit` — git commit hash
- `buildTime` — UTC build timestamp

### Build Script (`build.ps1`)

PowerShell script that cross-compiles for:
- `windows/amd64`
- `linux/amd64`
- `darwin/amd64`
- `darwin/arm64`

### GitHub Actions Workflow

Triggered on git tag push (`v*`):
1. Build binaries for all platforms
2. Create GitHub Release
3. Upload binaries as release assets

## Project Structure

```
exif-batch/
├── cmd/
│   ├── app.go                # urfave/cli app setup + commands
│   ├── run.go                # 'run' subcommand: flags, config/logger/scanner wiring
│   ├── pipeline.go           # per-folder/per-file orchestration: apply decisions, write, log
│   └── version.go            # 'version' subcommand
├── internal/
│   ├── config/
│   │   ├── config.go         # Config struct + Load()
│   │   ├── defaults.go       # default values (mirrors exif-batch.example.yaml)
│   │   ├── validate.go       # enum/timezone/batch-size validation
│   │   └── cli.go            # ApplyCLIOverrides (CLI flags win over YAML)
│   ├── scanner/
│   │   └── scanner.go        # recursive top-down walker, inheritance threading
│   ├── dateresolver/
│   │   ├── types.go          # ResolvedDate, DateSource, Warning
│   │   ├── resolver.go       # ResolveFileName / ResolveFolderName (priority + pattern order)
│   │   ├── patterns.go       # regex pattern matching, ambiguous-date rule, validation
│   │   ├── timestamp.go      # Unix timestamp detection
│   │   └── stats.go          # folder statistics (min/max/avg/clusters)
│   ├── coordinates/
│   │   └── coordinates.go    # coordinate-hint.yaml loader
│   ├── exif/
│   │   ├── runner.go         # Runner interface + execRunner (os/exec)
│   │   ├── reader.go         # exiftool batch-read wrapper
│   │   └── writer.go         # exiftool write wrapper (exif/sidecar/both, write_mode filtering)
│   ├── ui/
│   │   ├── interactive.go    # batch/file-by-file prompts
│   │   └── formatter.go      # table/header/stats formatting
│   ├── logging/
│   │   └── logger.go         # slog JSON setup, event name constants
│   └── testutil/
│       └── fixture.go        # BuildFixture: flat listing -> temp dir tree, for realistic tests
├── scripts/
│   └── Export-FolderStructure.ps1  # test-data generator (see below)
├── prod-data/                 # gitignored — real personal data, local only
│   ├── Requirements 01/tree.txt
│   └── prod-folder-file-structure.txt
├── exif-batch.example.yaml    # example configuration
├── build.ps1                  # cross-platform build script
├── LICENSE
├── .gitignore
├── .github/
│   └── workflows/
│       ├── build-and-test.yaml  # CI: build, test, vet
│       └── release.yml          # build + release workflow (tag push)
├── main.go
├── go.mod
├── go.sum
├── README.md
└── docs/
    ├── ARCHITECTURE.md
    └── IMPLEMENTATION.md
```

### Test Data Generation (`scripts/Export-FolderStructure.ps1`)

The only real data in this repo is `prod-data/Requirements 01/tree.txt`, a Windows `tree /F` dump of a real photo archive (gitignored — real personal filenames). This script turns it into privacy-safe test fixtures:

- `-TreeFile <path>` (default: the tree.txt above) parses the tree/F dump — including its corrupted box-drawing characters from a codepage mismatch — into a flat relative-path listing.
- `-SourcePath <dir>` recursively scans a real directory instead, recording only names, never content.
- Either mode writes to `-OutputPath` (default `prod-data/prod-folder-file-structure.txt`): one relative path per line, directories suffixed `/`.

`internal/testutil.BuildFixture` reads that listing and materializes it as empty files/dirs in a temp directory, so Go tests (e.g. `internal/scanner`'s realism test) can exercise date/pattern parsing against thousands of real-world messy filenames without any real photo content ever touching the repository.

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| External exiftool (not a Go EXIF library) | exiftool supports the widest range of formats (images + video), handles edge cases, and is battle-tested |
| YAML config over TOML/JSON | User preference; human-readable, supports comments |
| Patterns in config (not hardcoded) | New date formats can be added without recompiling |
| `slog` for logging | Go standard library, structured JSON, no external dependency |
| urfave/cli/v3 + viper | Lightweight CLI framework with YAML config binding via viper |
| Batch-read EXIF per folder | Performance: one exiftool invocation per folder instead of per file |
| No backup strategy | User decision — exiftool's own `-overwrite_original` is used; user can use `--dry-run` to verify first |
| `exif.Runner` interface around exiftool | Lets `Reader`/`Writer` be unit-tested against a fake; real integration tests run against an actual binary when one is available locally, skip automatically in CI |
| Inheritance off by default | Preserves the documented per-folder-only behavior (all UC-1..UC-12 examples stay valid); users opt in explicitly via config/flags |
| Sidecar via exiftool `-o`, not a second library | Reuses the same external-exiftool architecture decision — no new dependency for XMP handling |
