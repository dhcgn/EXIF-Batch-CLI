<#
.SYNOPSIS
Exports a folder/file NAME structure (never file content) as a flat
relative-path listing, usable as realistic test fixture data for
exif-batch's date/pattern parsing.

.DESCRIPTION
Two mutually exclusive modes:

  -SourcePath <dir>  Recursively scans a real directory with Get-ChildItem
                      and records only folder/file names.

  -TreeFile <file>    Parses an existing Windows `tree /F` text dump (e.g.
                      prod-data/Requirements 01/tree.txt, which may have
                      corrupted box-drawing characters from a codepage
                      mismatch) into the same flat format. This is the
                      default mode, pointed at the tree.txt already in this
                      repo.

Output format: one relative path per line, forward-slash separated,
directory entries suffixed with "/". internal/testutil.BuildFixture reads
this format to materialize an actual (empty-file) test directory tree for
Go tests.

prod-data/ is gitignored — the source tree.txt and the generated output
both contain (or are derived from) real personal filenames and must never
be committed. This script itself contains no personal data and is safe to
commit.

.EXAMPLE
./scripts/Export-FolderStructure.ps1
Parses the default tree.txt already in this repo.

.EXAMPLE
./scripts/Export-FolderStructure.ps1 -TreeFile "prod-data/Requirements 01/tree.txt" -OutputPath "prod-data/prod-folder-file-structure.txt"

.EXAMPLE
./scripts/Export-FolderStructure.ps1 -SourcePath "D:\Photos"
Scans a real folder directly instead of parsing a tree.txt dump.
#>
[CmdletBinding(DefaultParameterSetName = 'TreeFile')]
param(
    [Parameter(ParameterSetName = 'SourcePath', Mandatory = $true)]
    [string]$SourcePath,

    [Parameter(ParameterSetName = 'TreeFile')]
    [string]$TreeFile = "prod-data/Requirements 01/tree.txt",

    [string]$OutputPath = "prod-data/prod-folder-file-structure.txt"
)

$ErrorActionPreference = 'Stop'

function Export-FromSourcePath {
    param([string]$Path, [string]$OutFile)

    if (-not (Test-Path -LiteralPath $Path)) {
        throw "SourcePath '$Path' does not exist."
    }
    $root = (Resolve-Path -LiteralPath $Path).Path.TrimEnd('\', '/')

    $lines = Get-ChildItem -LiteralPath $root -Recurse -Force | ForEach-Object {
        $rel = $_.FullName.Substring($root.Length).TrimStart('\', '/') -replace '\\', '/'
        if ($_.PSIsContainer) { "$rel/" } else { $rel }
    }

    $lines | Set-Content -LiteralPath $OutFile -Encoding UTF8
    Write-Host "Wrote $($lines.Count) entries to $OutFile (live scan of $root)"
}

function Export-FromTreeFile {
    param([string]$Path, [string]$OutFile)

    if (-not (Test-Path -LiteralPath $Path)) {
        throw "TreeFile '$Path' does not exist."
    }

    # Windows `tree /F` output: lines 1-2 are headers, line 3 is the root
    # path. Every subsequent line is either a directory declaration
    # ("...+---Name") or a file entry (indentation + name). Both use a
    # uniform 4-character column width per indentation level: the
    # directory marker is literally "+---" (4 chars); a continuation
    # column is one glyph character + 3 spaces, or 4 plain spaces for an
    # ancestor with no more siblings — also 4 chars. The glyph itself
    # varies by source codepage, so it's detected empirically from the
    # file rather than assumed, and file-line indentation is only ever
    # consumed in whole 4-char blocks that exactly match "<glyph>   " or
    # "    " — never a greedy "any non-ASCII char" strip — so a real file
    # name that happens to start with an accented character can never be
    # mistaken for another indent column.
    $rawLines = Get-Content -LiteralPath $Path -Encoding UTF8

    if ($rawLines.Count -lt 3) {
        throw "TreeFile '$Path' doesn't look like a tree /F dump (too few lines)."
    }

    $rootName = ($rawLines[2].TrimEnd() -split '[\\/]') | Where-Object { $_ -ne '' } | Select-Object -Last 1
    if ([string]::IsNullOrWhiteSpace($rootName)) { $rootName = 'root' }

    $glyph = $null
    for ($i = 3; $i -lt $rawLines.Count; $i++) {
        $line = $rawLines[$i]
        if ($line.Length -gt 0 -and $line[0] -ne ' ' -and $line[0] -ne '+') {
            $glyph = $line[0]
            break
        }
    }

    $stack = New-Object System.Collections.Generic.List[string]
    $entries = New-Object System.Collections.Generic.List[string]
    $entries.Add("$rootName/")

    for ($i = 3; $i -lt $rawLines.Count; $i++) {
        $line = $rawLines[$i]
        if ($line.Trim().Length -eq 0) { continue }

        $markerIndex = $line.IndexOf('+---')

        if ($markerIndex -ge 0 -and ($markerIndex % 4) -eq 0) {
            $depth = $markerIndex / 4
            $name = $line.Substring($markerIndex + 4).Trim()
            if ($name.Length -eq 0) { continue }
            while ($stack.Count -gt $depth) { $stack.RemoveAt($stack.Count - 1) }
            $stack.Add($name)
            $entries.Add("$rootName/" + ($stack -join '/') + "/")
            continue
        }

        # File line: consume 4-char indent blocks until one doesn't match
        # exactly, then whatever remains (trimmed) is the file name.
        $pos = 0
        while ($pos + 4 -le $line.Length) {
            $block = $line.Substring($pos, 4)
            if ($block -eq '    ' -or ($glyph -and $block -eq "$glyph   ")) {
                $pos += 4
            } else {
                break
            }
        }
        $depthUnits = $pos / 4
        $name = $line.Substring($pos).Trim()
        if ($name.Length -eq 0) { continue }

        $parentDepth = $depthUnits - 1
        if ($parentDepth -le 0) {
            $entries.Add("$rootName/$name")
        } else {
            $take = [Math]::Min($parentDepth, $stack.Count)
            $parentComponents = $stack.GetRange(0, $take)
            $entries.Add("$rootName/" + ($parentComponents -join '/') + "/$name")
        }
    }

    $entries | Set-Content -LiteralPath $OutFile -Encoding UTF8
    Write-Host "Wrote $($entries.Count) entries to $OutFile (parsed from $Path, glyph='$glyph')"
}

$outDir = Split-Path -Parent $OutputPath
if ($outDir -and -not (Test-Path -LiteralPath $outDir)) {
    New-Item -ItemType Directory -Force -Path $outDir | Out-Null
}

if ($PSCmdlet.ParameterSetName -eq 'SourcePath') {
    Export-FromSourcePath -Path $SourcePath -OutFile $OutputPath
} else {
    Export-FromTreeFile -Path $TreeFile -OutFile $OutputPath
}
