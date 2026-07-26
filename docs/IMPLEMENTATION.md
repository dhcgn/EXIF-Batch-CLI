# Implementation Details — EXIF Batch

This document captures all use cases, edge cases, date parsing rules, and behavioral specifications that drive the implementation.

## Use Cases Reference

All use cases originate from the real-world folder structure in `prod-data/Requirements 01/tree.txt` (gitignored — contains real personal filenames; see [`scripts/Export-FolderStructure.ps1`](../scripts/Export-FolderStructure.ps1) for how it's turned into privacy-safe test fixtures).

---

### UC-1: Folder date + filename date-time

**Input:**
```
2019-03-01 Lakeside/
    VID_20190301_192045.mp4
```

**Behavior:**
- Folder date: `2019-03-01`
- Filename date: `2019-03-01 19:20:45` (from `VID_20190301_192045`)
- Filename has higher precision (includes time) → use filename date
- Folder and file agree on the date → no warning needed

**If file date differs from folder date:** warn the user and let them choose.

---

### UC-2: No folder date, filename has date

**Input:**
```
Digitized Photos/
    2005-05-13 001.JPG
    2005-05-13 002.JPG
```

**Behavior:**
- Folder date: none
- Filename date: `2005-05-13`
- → Use filename date for each file independently

---

### UC-3: Ambiguous date formats (dd-MM-yyyy vs MM-dd-yyyy)

**Input:**
```
Scannen Pfingsten 1987 Klettern/
    11-13-2018 12-18-17_039.jpg
```

**Behavior:**
- `11-13-2018`: month 13 is invalid → must be `MM-DD-YYYY` → `2018-11-13`
- Time part `12-18-17` → `12:18:17`
- **Rule:** If either the first or second component exceeds 12, the other must be the month.
- If both are ≤12 (ambiguous), prefer `DD-MM-YYYY` (European convention) and log a warning.

---

### UC-4: Two-digit years with separator notation

**Input:**
```
2Laundry Shop-6.8.04/
    Laundry Shop-6.8.04 001.jpg
```

**Behavior:**
- Parse `6.8.04` → day=6, month=8, year=04
- Two-digit year `04` → `2004` (threshold: 0-20 = 20xx)
- Result: `2004-08-06`
- Log hint: *"Approximated two-digit year '04' as 2004"*

---

### UC-5: Unix timestamp filename vs folder date conflict

**Input:**
```
2017-02-22 Lakeside Sternmarsch/
    1490631254191.jpg
```

**Behavior:**
- Folder date: `2017-02-22`
- Filename: `1490631254191` → 13-digit Unix ms → `2017-03-27 18:14:14` (Europe/Berlin)
- File date (`2017-03-27`) differs from folder date (`2017-02-22`) by 33 days
- → **Warn user:** *"File date 2017-03-27 differs from folder date 2017-02-22 (33 days)"*
- Let user choose: file date, folder date, or manual entry

---

### UC-6: Filenames that look like dates but aren't

**Input:**
```
2006_06_12 Island Trip 2006/
    103_0335.JPG
    Island Trip 20060001.JPG
```

**Behavior:**
- `103_0335.JPG`: no valid date pattern (103 is not a valid month or day combo)
- `Island Trip 20060001.JPG`: `20060001` could look like `YYYYMMDD` but month=00 is invalid → reject
- → Fall back to folder date `2006-06-12`
- **Key:** Pattern validation must check that month is 01-12 and day is 01-31

---

### UC-7: Year-only folder names

**Input:**
```
1994_Camping/
    1994_Camping (1).jpg

Trip 2013-Dateien/
    Trip 2013.pbf
    CoverPreview.jpg
    PD_0_File_001.JPG
```

**Behavior:**
- Folder `1994_Camping` → year `1994` → set date to `1994-01-01 00:00:00`
- Folder `Trip 2013-Dateien` → year `2013` → set date to `2013-01-01 00:00:00`
- Log hint: *"Only year found, setting to January 1st"*
- Files like `CoverPreview.jpg` and `PD_0_File_001.JPG` have no date in name → use folder year
- `.pbf` files are not EXIF-compatible → silently skip

---

### UC-8: Compact datetime in filename

**Input:**
```
Handy/
    20140920_155123.jpg
```

**Behavior:**
- Folder date: none
- Filename: `20140920_155123` → `2014-09-20 15:51:23`
- → Use filename date

---

### UC-9: Sparse date in filename with separators

**Input:**
```
Fotos Archiv/
    seaside-1-2-05 032.jpg
```

**Behavior:**
- `seaside-1-2-05`: extract `1-2-05` → day=1, month=2, year=05
- Two-digit year `05` → `2005`
- Result: `2005-02-01 00:00:00`
- Folder has no date → no conflict

---

### UC-10: Folder year-only with file dates in range

**Input:**
```
2009/
    2009-06-11 11.13.25.jpg
    2009-11-17 22.05.41.jpg
```

**Behavior:**
- Folder date: `2009` (year only) → `2009-01-01`
- File dates: `2009-06-11` and `2009-11-17` — both within year 2009
- File dates are within the folder year → **no warning**
- Use file-level dates (higher precision) per priority rules

---

### UC-11: Folder without date, mixed file dates → statistics

**Input:**
```
Mixed Dates/
    20141228_133338.jpg     → 2014-12-28 13:33:38
    20150809_184141.jpg     → 2015-08-09 18:41:41
    IMG_1502.JPG            → no date
```

**Behavior:**
1. Parse each file:
   - `20141228_133338.jpg` → `2014-12-28 13:33:38`
   - `20150809_184141.jpg` → `2015-08-09 18:41:41`
   - `IMG_1502.JPG` → no date from any source
2. Compute statistics:
   - Min: `2014-12-28`
   - Max: `2015-08-09`
   - Span: 224 days
   - Offset: `224 × 0.10 = 22.4` → **22 days** (truncate)
   - Average: `2015-04-19` (midpoint)
3. Clusters:
   - Min cluster `[2014-12-28, 2015-01-19]`: 1 file
   - Max cluster `[2015-07-18, 2015-08-09]`: 1 file
   - Avg cluster `[2015-03-28, 2015-05-11]`: 0 files
4. `IMG_1502.JPG` has no date → propose the average `2015-04-19`
5. Display this summary to the user before prompting

---

### UC-12: Mixed timestamp formats in one folder

**Input:**
```
Pfarrsaal/
    1492008541104.jpg       → Unix ms → 2017-04-12 18:29:01 (Europe/Berlin)
    20150810_132501.jpg     → 2015-08-10 13:25:01
```

**Behavior:**
- Each file parsed independently with its own format
- Folder has no date
- Mixed dates: statistics are computed
- Both files have dates, so no "unresolved" files

---

### UC-13: Folder date inheritance into subfolders

**Input:**
```
2020-05-01 Trip/               (inheritance.folder_date: true)
    raw/
        photo.jpg               (no date in name)
```

**Behavior:**
- `raw` has no date in its own name and `photo.jpg` has no date in its name either.
- Because `inheritance.folder_date` is enabled, `raw` inherits `2020-05-01` from its parent.
- `photo.jpg`'s proposed date becomes `2020-05-01`, source `FolderInherited` (shown as `FD*` in the interactive table, `folder_inherited` in the log).
- With inheritance disabled (the default), `photo.jpg` would get no date from folder/filename at all (falling back to the folder's file-date average if siblings have dates, else none).

---

### UC-14: Sidecar persistence

**Input:** `persist_mode: sidecar`, a folder of `.jpg` files with resolved dates.

**Behavior:**
- No file's own EXIF data is touched.
- For each file, exif-batch creates or updates `<file>.jpg.xmp` next to it with the resolved date-time (and GPS, if `write_mode` includes coordinates).
- A first-time sidecar is created via `exiftool -o <file>.jpg.xmp -DateTimeOriginal=... <file>.jpg` (copies existing metadata into the new sidecar and applies the override in one pass); an existing sidecar is updated in place instead.
- `persist_mode: both` does this in addition to writing the file's own EXIF.

---

### UC-15: Undated derivative next to a dated sibling

**Input:**
```
1982_02_01 Countryside/
    IMG_2038.tif                (no EXIF; name has no real date — "2038" only matches the weak year-only fallback)
    IMG_2038_bearbeitet-1.JPG   (EXIF: 2004-12-30 11:34:39)
    IMG_2038_bearbeitet-1.tif   (no EXIF)
```

**Behavior:**
- `IMG_2038.tif` and `IMG_2038_bearbeitet-1.tif` share the leading name prefix `IMG_2038` with `IMG_2038_bearbeitet-1.JPG` (see "Sibling Matching" below) — both inherit `2004-12-30 11:34:39` from it, source `Sibling`.
- Without sibling matching, both `.tif` files would instead get `2038-01-01` from the weak year-only fallback misreading "2038" as a year — sibling matching is tried well before that fallback (see "Date Resolution Priority").

### UC-16: Undated file bracketed by dated neighbors

**Input** (a folder with no folder date of its own):
```
a_20190101_120000.jpg   (filename date: 2019-01-01 12:00:00)
b_notes.jpg             (no EXIF, no filename date, no sibling)
c_20190105_120000.jpg   (filename date: 2019-01-05 12:00:00)
```

**Behavior:**
- `b_notes.jpg` has no date of its own and no sibling, but the nearest dated files immediately before (`a_...`) and after (`c_...`) it in sorted filename order both resolved to a date — it gets the midpoint, `2019-01-03 12:00:00`, source `Neighbor`.
- If only one side had a dated file (e.g. `b_notes.jpg` were the last file, with nothing after it), neighbor interpolation does **not** apply — a one-sided guess is not a genuine interpolation, and unrelated naming schemes can sort next to each other with no real temporal relationship. The file falls through to the year-only fallback, then the whole-folder average, same as before this feature existed.

---

## Date Resolution Priority

The full per-file priority (highest first), implemented as a sequence of passes over each folder's file list in `internal/scanner`'s `resolveFiles` (later passes only ever apply to files still unresolved by every earlier one):

1. **Existing EXIF** — the file's own `DateTimeOriginal`.
2. **Sibling match** — another file in the same folder whose name shares the same leading prefix (see "Sibling Matching" below) already resolved a date via EXIF (pass 1); reuse it exactly, source `Sibling`.
3. **File name (strong patterns)** — every configured `date_patterns` entry except the year-only one, plus Unix timestamp detection. Source `FileName`.
4. **Folder name** (own) or **inherited folder date** (`inheritance.folder_date: true`).
5. **Neighbor interpolation** — only reached when the folder has no date of its own: the midpoint between the nearest dated files immediately before and after this one in sorted filename order, when BOTH sides have one (see UC-16). Source `Neighbor`, `Approximated: true`.
6. **File name (year-only)** — the held-back weak fallback (a bare 4-digit number read as a year). Source `FileName`, `Approximated: true`.
7. **Average** — the folder's average file date (see Folder Statistics / UC-11).

### Sibling Matching

Files are grouped by the leading non-digit-then-digit run of their name (regex `^\D*\d+` against the extension-less stem), e.g. `IMG_2038` out of both `IMG_2038.tif` and `IMG_2038_bearbeitet-1.JPG` — everything after that prefix (suffixes, extension) is ignored for grouping purposes. A name with no leading digit run (e.g. `notes.jpg`) is never grouped. Within a group, a file that already has its own EXIF is never overwritten by a sibling's date — sibling matching only fills files with no EXIF of their own.

### Day Precision

Every `ResolvedDate` (`internal/dateresolver`) carries a `DayPrecision` bool alongside `Approximated`: `true` when the day component came from an explicit regex capture rather than being defaulted to the 1st. It's `false` for a year-only date (no day group in the pattern at all) and for `underscore_date`'s optional year-month form (e.g. `1981_11`, no day captured); `true` for every other pattern, including two-digit-year ones (`6.8.04`) where the day itself is still explicit even though the year is a guess. A resolved date is only a genuine, complete `yyyy-MM-dd` when **both** `DayPrecision` is true **and** `Approximated` is false — this combined check is what `--safe-auto-mode` uses to decide whether a folder's date is trustworthy enough to blindly backfill undated files (see "Safe-Auto-Mode" above).

---

## Date Parsing Rules

### Pattern Matching Order

Patterns are tried in the order defined in the YAML config. First match wins. This order matters because more specific patterns should be tried before general ones.

**Recommended pattern order:**

1. `YYYYMMDD_HHMMSS` — most specific (e.g., `20190301_192045`)
2. `YYYY-MM-DD HH.MM.SS` — with dot time separators (e.g., `2009-06-11 11.13.25`)
3. `YYYY-MM-DD` — ISO date (e.g., `2019-03-01`)
4. `YYYY_MM_DD` — underscore date (e.g., `2006_06_12`); the day group is optional, so `YYYY_MM` alone (e.g. `1981_11 Farmhouse`) resolves to the 1st of that month instead of falling through to year-only
5. `MM-DD-YYYY HH-MM-SS` — US format with time (e.g., `11-13-2018 12-18-17`)
6. `DD.MM.YY` — European short with dots (e.g., `6.8.04`)
7. `D-M-YY` — sparse with dashes (e.g., `1-2-05`)
8. `VID_YYYYMMDD_HHMMSS` — video prefix (e.g., `VID_20190301_192045`)
9. `IMG_YYYYMMDD_HHMMSS` — image prefix
10. Unix timestamp (10 or 13 digits) — handled separately, not via regex
11. `YYYY` — year only (e.g., `1994`) — tried last as it's least specific

### Regex Patterns

Each pattern in the config uses **named capture groups**:

```yaml
- name: "YYYYMMDD_HHMMSS"
  pattern: '(?P<year>\d{4})(?P<month>\d{2})(?P<day>\d{2})[_\s](?P<hour>\d{2})(?P<minute>\d{2})(?P<second>\d{2})'
  description: "Compact datetime like 20190301_192045"
```

### Validation After Capture

After regex matching, the captured values MUST be validated:
- `month`: 1–12
- `day`: 1–31 (ideally accounting for month length)
- `hour`: 0–23
- `minute`: 0–59
- `second`: 0–59
- If validation fails, the pattern is rejected and the next pattern is tried.

### Two-Digit Year Resolution

```
if year >= 0 && year <= 20:
    fullYear = 2000 + year
else if year >= 21 && year <= 99:
    fullYear = 1900 + year
```

Always log: `WARN: Approximated two-digit year 'XX' as YYYY`

### Unix Timestamp Detection

Handled as a **separate step**, not via the regex pattern list:

1. Extract the filename stem (without extension)
2. Check if the entire stem is a number
3. If 13 digits: divide by 1000, treat as Unix seconds
4. If 10 digits: treat as Unix seconds
5. Validate: `min_epoch <= timestamp <= max_epoch`
6. Convert to local time using configured timezone

### Year-Only Matching

Lowest priority pattern. Matches a standalone 4-digit year (1900–2099).
Sets the date to `YYYY-01-01 00:00:00`.

---

## Coordinate Hint Files

### Format

```yaml
# coordinate-hint.yaml
latitude: 12.3456
longitude: 65.4321
```

### Rules

- File must be named exactly `coordinate-hint.yaml`
- Placed in a folder, applies to all processable files in that folder only
- Not inherited by subfolders by default (each subfolder needs its own file if desired) — set `inheritance.coordinates: true` (or `--inherit-coordinates`) to let it cascade into subfolders that have no hint of their own
- Both `latitude` and `longitude` are required; if either is missing, skip with a warning
- Values are decimal degrees (WGS84)
- Applied to **every** file in the folder regardless of its date decision — including a file whose own EXIF date-taken is being kept as-is (action `SKIP`). The coordinate write is independent of whether a date is written; a file is never left without its folder's GPS hint just because its date needed no change.

---

## Interactive UI Specifications

Before the first folder is shown, a one-time legend explains every prompt option and its scope (in particular that `A`/`S`/`O` apply only to the displayed batch, not the whole folder). Printed once at startup, not repeated per folder; skipped entirely in `--non-interactive-change-everything` mode since no prompts are shown there.

### Batch Display

For each folder, display files in batches of `batch_size` (default 10):

```
┌─ Folder: 2019-03-01 Lakeside ──────────────────────────────────────────────┐
│  Folder date: 2019-03-01                                                  │
│  GPS: 12.3456, 65.4321 (from coordinate-hint.yaml)                        │
├───┬────────────────────────────┬──────────────────┬────────────────────┬───┬────┤
│ # │ File                       │ Existing EXIF    │ Proposed           │Src│GPS │
├───┼────────────────────────────┼──────────────────┼────────────────────┼───┼────┤
│ 1 │ VID_20190301_192045.mp4    │ —                │ 2019-03-01 19:20:45│ FN│SET │
│ 2 │ IMG_0042.JPG               │ 2019-03-01 18:30 │ (keep)             │ EX│SET │
│ 3 │ photo.jpg                  │ —                │ 2019-03-01 00:00:00│ FD│SET │
└───┴────────────────────────────┴──────────────────┴────────────────────┴───┴────┘
Source: FN=FileName, EX=EXIF, FD=FolderDate, FD*=FolderInherited, UT=UnixTimestamp, AV=Average, SB=Sibling, NB=Neighbor
GPS: SET=this run will write the folder's coordinate to the file (regardless of the date Action), —=no coordinate to write

[A]ccept batch | [S]kip batch | [F]ile-by-file | [O]verride batch | [D]folder date batch | [X]Skip folder | [Q]uit
```

The `GPS` column is computed once per batch (`folderHasPendingCoordinates`: `fc.Coordinates != nil` and `write_mode` includes coordinates) and applies uniformly to every row — it is not a per-file check, since the EXIF reader doesn't read back each file's existing GPS tags to compare against the hint. It is deliberately independent from the date `Action` column: row 2 above is `Action: SKIP` (existing EXIF date is kept) but `GPS: SET` — the coordinate write happens regardless of whether the file's date changes (see "Skipping Fully-Tagged Folders" and `coordinates_written` in Logging Specification).

**Source abbreviations:**
- `FN` — FileName
- `EX` — Existing EXIF (kept)
- `FD` — FolderDate
- `FD*` — FolderInherited (cascaded from an ancestor folder; only when `inheritance.folder_date` is enabled)
- `UT` — UnixTimestamp
- `AV` — Average (computed)
- `SB` — Sibling (copied from a same-named-prefix file's EXIF; see "Date Resolution Priority")
- `NB` — Neighbor (interpolated from the nearest dated files before/after; see "Date Resolution Priority")

### Batch Actions

`A`/`S`/`O`/`D` are named "batch", not "all", because they apply **only to the batch of files just printed above the prompt** — a folder with more files than `batch_size` shows another batch prompt afterward. This scope is also explained once in a legend printed at startup, before the first folder is shown.

| Key | Action |
|-----|--------|
| `A` | Accept batch — write the proposed date for every file in *this batch* (files that already have EXIF are left alone) |
| `S` | Skip batch — write nothing for any file in *this batch* |
| `F` | Switch to file-by-file mode for *this batch* |
| `O` | Override batch — write the proposed date for every file in *this batch*, including ones that already have EXIF |
| `D` | Folder date batch — write the *folder's* resolved date to every file in *this batch*, regardless of what's currently proposed (including ones that already have EXIF); the batch-level shortcut for `[D]folder date` below, without switching to file-by-file |
| `X` | Skip folder — abandon everything else in the *current folder* (all remaining batches) and move to the next folder |
| `Q` | Quit the program entirely |

`X` (skip folder) is available at every prompt — batch menu, file-by-file, and existing-EXIF — not just the batch menu. It differs from `Q` in scope: `X` abandons only the current folder; `Q` stops the whole run.

### File-by-File Prompts

```
[2/10] VID_20190301_192045.mp4
  Proposed: 2019-03-01 19:20:45 (source: filename)
  Existing: —
  [Y]es | [N]o | [D]folder date | [E]dit date manually | [X]Skip folder | [Q]uit >
```

`[D]folder date` writes the *folder's* resolved date for this file specifically, regardless of what's currently proposed — a shortcut for the common case where the filename's date is known to be wrong (e.g. a scan date rather than the photo date) and the folder's date should be used instead, without having to retype it via `[E]dit`. If the folder has no date of its own, `[D]` prints a message and re-prompts the same file rather than silently doing nothing.

For files with existing EXIF:
```
[3/10] IMG_0042.JPG
  Proposed: (keep existing) 2019-03-01 18:30:00
  Existing: 2019-03-01 18:30:00
  ⚠ File already has EXIF data
  [K]eep | [O]verride | [D]folder date | [E]dit date | [X]Skip folder | [Q]uit >
```

Here `[O]verride` uses the best available alternative (the filename date if one was found, else the folder's date), while `[D]folder date` always uses the folder's date specifically, even when a (possibly wrong) filename date exists.

### Manual Date Entry

When user presses `E`:
```
Enter date-time (YYYY-MM-DD HH:MM:SS) or just date (YYYY-MM-DD):
> 2019-03-01 15:00:00
```

Validate input before accepting.

---

## Non-Interactive Mode

Flag: `--non-interactive-change-everything`

Behavior:
- Process every file without any prompts
- Apply the proposed date (priority: EXIF > sibling > filename (strong) > folder > neighbor > filename (year-only) > average — see "Date Resolution Priority")
- **Override** existing EXIF with the proposed date if a higher-precision source is available
- Log every action to the structured JSON log
- Exit with code 0 on success, non-zero on errors

---

## Safe-Auto-Mode

Flag: `--safe-auto-mode` — "auto" means no user interaction, full stop, so this flag **implies** `--non-interactive-change-everything` (`cmd/run.go`'s `runAction` computes `nonInteractive := cmd.Bool("non-interactive-change-everything") || safeAutoMode`); you never need to pass both.

It gives two specific, essentially risk-free changes priority over the rest of the normal non-interactive apply-everything behavior (which otherwise applies *every* inferred date, including weaker sources like a whole-folder average or a bare year read from a filename). Safe-auto-mode runs once per folder, before `applyBatch`:

1. **GPS coordinates, everywhere.** If the folder has a resolved coordinate (own or inherited `coordinate-hint.yaml`) and `write_mode` includes coordinates, it's written to **every** file in the folder, regardless of that file's date status.
2. **The folder's own date, on undated files only, and only when it's a genuine full date.** A file with no existing EXIF gets the *folder's* date specifically (never a filename, sibling, or average-derived guess) — but only when the folder's own resolved date is a complete, non-guessed, day-precision date (`DayPrecision && !Approximated` on the resolved date — see "Date Resolution Priority" and "Year-Only Matching"). A folder named just a year (`1994`) or year-month (`1981_11`, no day) does not qualify; those undated files fall through to rule 3 below instead. A file that already has EXIF is never touched beyond its GPS tags.

Anything not covered by these two rules — a folder with no full date, or a file that already has EXIF and no pending coordinate — still gets fully auto-applied by the normal non-interactive path, exactly as plain `--non-interactive-change-everything` would. A console line reports what the safe rules did per folder when they did anything: `Folder: <path> - safe-auto-mode: set date on N file(s), wrote GPS to M file(s)` (with a `(dry run)` suffix under `--dry-run`).

Because this runs *before* the `skip_complete_exif_folders` check, a folder it fully resolves (every file now dated, GPS fully written) can go on to be silently auto-skipped by that feature in the very same run — see "Skipping Fully-Tagged Folders" below.

---

## Skipping Fully-Tagged Folders

Config key `skip_complete_exif_folders` (default `false`), CLI flag `--skip-complete-exif-folders`.

When enabled, a folder is a *candidate* to be skipped entirely — no prompts, no writes, no folder-level warnings or statistics computed — if **every** file in it already has `DateTimeOriginal` set (this check runs *after* Safe-Auto-Mode's pre-pass, so anything it just resolved counts). Two checks can still veto the bypass (see below); if neither applies, a one-line notice is printed to the console (`Folder: <path> - skipped (all N files already have a date-taken)`) and an INFO-level `folder_already_tagged` event is logged, so runs are auditable even though nothing was written. A folder where even one file lacks a date is processed normally regardless.

This applies in both interactive and non-interactive mode, and is independent of `--dry-run`.

**Drift tolerance check:** config key `date_drift_tolerance_days` (default `1`), CLI flag `--date-drift-tolerance-days`. The folder's own resolved date (own or inherited) is compared, by calendar date, against the min/max range of those files' existing EXIF dates. If it drifts more than `date_drift_tolerance_days` outside that range — a sign the folder was misnamed, or its files carry EXIF from a different shoot/scan than the folder name suggests — the folder is **not** bypassed; it falls through to normal processing instead. A WARN-level `folder_date_out_of_range` event is logged and an additional console line is printed, ending with a ready-to-use filter value for a rerun: `--folder-filter "^<regex-escaped folder path>$"` (see "Filtering Which Folders Run" below). Drift within tolerance (e.g. a folder dated by day while a photo in it carries a specific time later that same day) is not flagged and the folder is still bypassed.

**Pending coordinates check:** if the folder has a resolved coordinate (own or inherited `coordinate-hint.yaml`) and `write_mode` includes coordinates, the folder is likewise **not** bypassed — the EXIF reader doesn't read back existing GPS tags, so there's no cheap way to confirm the hint has already reached every file. A WARN-level `folder_pending_coordinates` event is logged and the folder is processed normally, ensuring the coordinate write actually happens (see "GPS Coordinates" under Coordinate Hint Files above). This check is skipped when Safe-Auto-Mode already wrote GPS to every file in the folder this run.

---

## Filtering Which Folders Run

Config key `folder_filter` (default `""`, no filter), CLI flag `--folder-filter <regex>`.

A Go regex (RE2), matched as an unanchored/partial match against each folder's full path — same convention as `date_patterns`. Only folders whose path matches are shown, prompted for, or written to. Non-matching folders are still walked internally (so `inheritance.folder_date` / `inheritance.coordinates` keep cascading correctly into a matching descendant even when its ancestors don't match), they're just never emitted to the pipeline.

Use it to target one folder exactly (anchor with `^...$` and escape any regex metacharacters in the path — the `folder_date_out_of_range` warning above prints exactly this value for you) or many folders at once (e.g. `--folder-filter "2019-03"` matches every folder whose path contains that substring). An invalid regex fails config validation immediately, before any folder is walked.

---

## Logging Specification

### Format

Go `log/slog` with JSON handler.

### Log Entry Fields

| Field | Type | Description |
|-------|------|-------------|
| `time` | string (ISO 8601) | Timestamp of the log entry |
| `level` | string | `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `msg` | string | Event type (see below) |
| `file` | string | Relative path to the processed file |
| `folder` | string | Relative path to the containing folder |
| `source` | string | `exif`, `filename`, `folder`, `unix_timestamp`, `average`, `manual` |
| `proposed_date` | string (ISO 8601) | The date that was/would be written |
| `existing_exif` | string or null | Existing EXIF date, null if none |
| `action` | string | `set`, `skip`, `override`, `error` |
| `dry_run` | bool | Whether this was a dry-run |
| `gps_lat` | float or null | GPS latitude if set |
| `gps_lon` | float or null | GPS longitude if set |
| `warning` | string or null | Warning message if applicable |
| `sidecar_file` | string or null | XMP sidecar file name, when `persist_mode` is `sidecar` or `both` |

### Event Types (`msg`)

- `exif_written` — EXIF tags successfully written
- `exif_skipped` — file skipped (already has EXIF, user chose keep)
- `exif_override` — existing EXIF overridden
- `exif_error` — exiftool write failed
- `date_conflict` — file date differs from folder date
- `year_approximated` — two-digit year was expanded
- `year_only` — only year available, set to Jan 1st
- `unix_timestamp_detected` — filename is a Unix timestamp
- `no_date_found` — no date could be determined for file
- `folder_statistics` — computed min/max/avg for a folder
- `dry_run_preview` — would-be change in dry-run mode
- `file_unsupported` — file extension not in supported list (DEBUG level)
- `sidecar_written` — an XMP sidecar file was created/updated (`persist_mode: sidecar` or `both`)
- `folder_read_error` — a folder couldn't be listed (e.g. permission denied); walk continues with siblings
- `folder_skipped` — the user chose `[X]Skip folder` at any prompt; the rest of that folder is abandoned and the walk continues with the next one
- `folder_already_tagged` (INFO) — `skip_complete_exif_folders` is enabled, every file in the folder already had `DateTimeOriginal` set, and neither veto below applied; the folder was bypassed entirely
- `folder_date_out_of_range` (WARN) — a folder that would otherwise get `folder_already_tagged` has a resolved folder date drifting more than `date_drift_tolerance_days` outside the range of its files' existing EXIF dates; the folder was **not** bypassed, and this includes a `--folder-filter` value for a targeted rerun
- `folder_pending_coordinates` (WARN) — a folder that would otherwise get `folder_already_tagged` has a resolved coordinate that `write_mode` says should be written; the folder was **not** bypassed, so the coordinate write can actually happen
- `coordinates_written` — GPS coordinates written to a file whose date was left untouched (already correct, or nothing to override with); fields `gps_lat`/`gps_lon` carry the written coordinate

---

## Supported File Extensions (Defaults)

### Images
`.jpg`, `.jpeg`, `.tiff`, `.tif`, `.png`, `.heic`, `.heif`, `.webp`, `.dng`, `.cr2`, `.cr3`, `.nef`, `.arw`, `.orf`, `.rw2`, `.pef`, `.srw`

### Video
`.mp4`, `.mov`, `.avi`, `.mkv`, `.m4v`, `.3gp`, `.mts`, `.m2ts`

### Explicitly Skipped (not EXIF-compatible)
`.psd`, `.pse`, `.pdf`, `.pbf`, `.dll`, `.ini`, `.txt`, `.info`, `.doc`, `.docx`, `.xls`, `.xlsx`

---

## Edge Cases & Guards

| Edge Case | Handling |
|-----------|----------|
| Empty folder | Skip silently, log at DEBUG |
| Folder with only non-supported files | Skip silently, log at DEBUG |
| Permission denied on file | Log ERROR, continue with next file |
| Permission denied on folder (can't list it) | Log ERROR (`folder_read_error`), skip that subtree, continue with siblings |
| exiftool not found | Fatal error, exit with message |
| exiftool write fails | Log ERROR for that file, continue |
| Extremely large folder (thousands of files) | Process in batches, no memory issue (stream/iterator) |
| Symbolic links | Follow by default (configurable?) |
| Duplicate date patterns matching | First match wins (config order) |
| File name has no extension | Skip (can't determine type) |
| `coordinate-hint.yaml` is malformed | Log WARN, skip coordinates for that folder |
| Timezone not valid IANA name | Fatal error at startup |
| `--dry-run` + `--non-interactive-change-everything` | Valid combo: preview all changes, write nothing |
