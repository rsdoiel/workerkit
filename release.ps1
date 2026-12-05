<#
.SYNOPSIS
Release script for workerkit on GitHub, using gh.

.DESCRIPTION
Written for workerkit, from a start made by CMTools, and kept by hand. It does
what release.bash does: drafts a release of HEAD holding the archives in dist
and their checksums. It commits, tags and pushes nothing. Not tested on Windows.

.PARAMETER DryRun
Do everything up to the prompt and send nothing.
#>
param([switch]$DryRun)

$ErrorActionPreference = "Stop"
function Fail($message) {
    [Console]::Error.WriteLine("release.ps1: ${message}")
    exit 1
}

Set-Location $PSScriptRoot
$package = "workerkit"
$meta = Get-Content codemeta.json -Raw | ConvertFrom-Json
if ($meta.version -notmatch '^[0-9][0-9a-zA-Z._-]*$') { Fail "unexpected version in codemeta.json" }
$tag = "v$($meta.version)"
if (-not $meta.releaseNotes) { Fail "codemeta.json has no releaseNotes" }

if (git status --porcelain --untracked-files=no) { Fail "tracked files have uncommitted changes" }
$head = git rev-parse HEAD
$branch = git rev-parse --abbrev-ref HEAD
$remote = "$(git ls-remote origin "refs/heads/${branch}")" -split '\s+' | Select-Object -First 1
if ($remote -ne $head) { Fail "HEAD is not the tip of origin/${branch}; push, or pull first" }

$archives = @(Get-ChildItem -Path dist -Filter "${package}-${tag}-*.zip" -ErrorAction SilentlyContinue)
if ($archives.Count -eq 0) { Fail "no archives of ${tag} in dist; run make release" }
$checksums = "dist/${package}-${tag}-checksums.txt"
$lines = $archives | ForEach-Object {
    "$((Get-FileHash -Path $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)"
}
# Without a byte order mark or carriage returns, so that installer.sh can read it.
[System.IO.File]::WriteAllText((Join-Path $PSScriptRoot $checksums), (($lines -join "`n") + "`n"))

Write-Output "draft release ${tag} of ${head}, with notes:"
Write-Output $meta.releaseNotes
Write-Output "and files:"
@($checksums) + ($archives | ForEach-Object { "dist/$($_.Name)" }) | ForEach-Object { "  $_" }
if ($DryRun) {
    Write-Output "dry run: nothing was sent"
    exit 0
}

if ((Read-Host -Prompt "Create the draft release on GitHub with gh? (y/N)") -ne "y") {
    Write-Output "nothing was sent"
    exit 0
}
$notes = New-TemporaryFile
try {
    Set-Content -Path $notes -Value $meta.releaseNotes
    gh release create $tag --draft --target $head --notes-file $notes `
        $checksums @($archives | ForEach-Object { $_.FullName })
    if ($LASTEXITCODE -ne 0) { Fail "gh failed; if it left a draft, delete it and run again" }
} finally {
    Remove-Item $notes
}
Write-Output "drafted ${tag}; check it on GitHub and publish it there"
