---
title: wk-release
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk release — release order and release checks

# SYNOPSIS

wk release order

wk release check [NAME]

# DESCRIPTION

release order writes, as Markdown, the modules that need a release, ordered so
that each needs only one. A released module is listed when a direct requirement
was added, removed or changed since its latest release tag, or when it directly
requires a listed module. A module follows every listed module it requires;
modules of one stage are independent. Modules never released are named apart.

Tags are read from the local clones, so fetch them first if releases were made
elsewhere. The go.mod compared is the one in the working tree. Nothing is
changed.

release check says whether a listed, cloned project is consistent for
release; without NAME, the one containing the current directory. It writes
nothing, and asks origin about the tag and the branch. The version meant is
that of codemeta.json. Every check is run:

version
: codemeta.json has a version

version-file
: version.go and version.ts, where present, carry it; go.mod needs version.go,
  and deno.json without a go.mod needs version.ts

citation
: CITATION.cff carries the version, and datePublished as date-released

date
: datePublished and dateModified are today

installer
: installer.sh and installer.ps1, where present, default to the version or to
  latest

tag
: the version is not yet tagged here or on origin

notes
: releaseNotes is written, and differs from that at the highest v* tag

requirements
: codemeta sync would report no difference

go-version
: go.mod's go line is not older than the Go in use, and modules one level
  below state the same

committed
: tracked files have no uncommitted changes, and HEAD is the tip of the same
  branch on origin. Untracked files that are not ignored are warned about

It prints a tab-separated check and message for each failure; --json lists
every check as ok, failed, skipped (it does not apply) or error (it could not
be run). The exit status is 1 if a check fails. When one cannot be run, the
others still are, and the status is that of the error.

