---
title: wk-repo
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk repo — the Git repositories of a workspace

# SYNOPSIS

wk repo status [NAME]

wk repo clone [NAME...]

wk repo pull [NAME...]

wk repo ignore [--write]

# DESCRIPTION

repo status prints tab-separated name, state, branch, ahead, behind and kind,
with "-" for a value that is absent. It reports the workspace repository
(named "."), then every listed project, then unlisted repositories, named by
path.

The state is clean, dirty (including untracked files), not-git or missing.
Ahead and behind compare with the upstream as last fetched; no remote is
contacted, and nothing is changed.

Unlisted repositories are searched for three levels deep, skipping hidden
directories, Reference, tmp, node_modules, vendor and testdata. Symbolic links
are not followed.

A repository that cannot be read is reported on standard error; the others are
still listed.

repo clone clones listed projects that have a URL and no directory into the
directory named after the project; without NAME, all of them. https URLs at
GitHub, Codeberg, GitLab and Bitbucket are cloned over SSH. Other https, ssh
and git@host: URLs are used as written; anything else is refused. The results
are cloned, present, no-url and failed.

repo pull fetches, then fast-forwards the current branch to its upstream. It
never merges, rebases or discards local changes. Without NAME it takes every
listed project that is a clone; NAME may be anything repo status reports,
including "." and unlisted repositories. The results are updated, current,
no-upstream, diverged, blocked and failed.

Both act without asking. Every name is checked before anything is done, then
every project is attempted; the exit status is that of the first failure. Each
project with something to say gets a tab-separated name and result line;
present and current are listed only for projects named. Counts go to standard
error.

repo ignore looks below the workspace root for directories holding .git or
.ignore_this that git does not ignore, and prints their paths, exiting 1 if
there are any. It looks inside neither those, nor ignored directories, nor
symbolic links; submodules are left alone, and a personal exclude file does not
count. With --write it appends an anchored entry for each to .gitignore,
keeping the text already there.

