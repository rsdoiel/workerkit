---
title: wk
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk — curate a workspace of projects

# SYNOPSIS

wk [OPTIONS] NOUN VERB [PARAMETERS]

# DESCRIPTION

wk works in a workspace: the nearest directory, from the current one upward,
that holds Experiments.md or Projects.md. A project is an entry in that
file's definition lists.

A file wk writes is written beside its place and then moved there, so that a
run that fails leaves no file cut short. A run that is killed may leave a file
ending .tmp.

# COMMANDS

help [TOPIC]
: this page, or a topic; "wk help index" lists the topics

version
: the version, the same as --version

license
: the license, the same as --license

project list
: the listed projects, one per line

project show [NAME]
: one project; without NAME, the one containing the current directory

project create NAME go module|cli [--description TEXT] [--section NAME]
: set up a new project, or adopt a directory

repo status [NAME]
: the state of the workspace's repositories

repo clone [NAME...]
: clone listed projects that are missing

repo pull [NAME...]
: fetch and fast-forward clones

repo ignore [--write]
: nested repositories that .gitignore misses

deps check [NAME...]
: requirements on your own Go modules that are out of date

release order
: the Go modules that need a release, in order

release check [NAME]
: where a project is not consistent for release

codemeta sync [NAME...] [--write]
: bring codemeta.json into step with go.mod

handoff new SLUG [PROJECT|workspace]
: start a hand-off and point STATE.md at it

todo sync
: synchronize TODO.md here with GitHub issues

todo diff
: what todo sync would change; changes nothing

todo check
: whether TODO.md can be read, and what in it is tied to GitHub

# OPTIONS

-h, --help
: display help

-v, --version
: display the version

-l, --license
: display the license

-j, --json
: write results, and failures, as JSON

-w, --write
: make the changes a command reports; repo ignore and codemeta sync only

--description TEXT
: one line describing the project; project create only

--section NAME
: the project list heading for a new entry; project create only

# PROGRAMS

wk runs other programs, which must be on PATH: git for repo, deps, release and
project create; go for release check of a Go project and for project create;
cmt and kb for project create; gh for todo sync and todo diff. The todo verbs
work on the TODO.md in the current directory and need no workspace.

# CONFIGURATION

project create, deps, release and codemeta read wk.json at the workspace root:

~~~
{ "modulePrefix": "github.com/NAME/" }
~~~

project create also needs copyrightHolder, author (a list, copied into
codemeta.json), license (its URL), licenseFile (a file in the workspace holding
its text) and section (the project list heading for new entries).

modulePrefix begins the paths of your own Go modules. The Go commands work on the go.mod
files at the root of each listed, cloned project and in the directories
immediately below it.

# EXIT STATUS

0
: success

1
: no project or repository of that name; a todo diff that finds sync would change something; no URL to clone; a repository that
  has diverged or whose local changes are in the way; a directory that is not
  ignored, a stale requirement, or a codemeta.json out of step, without
  --write; a failed release check; a directory project create cannot adopt

2
: bad command line, or unknown help topic

65
: a codemeta.json, go.mod or repository could not be read, a URL is
  unsupported, modules require each other in a cycle, or a hand-off has no State
  Recap

66
: no workspace, a named input is missing, or repo ignore found no Git
  repository at the workspace root

69
: a program wk needs is not available or fails, a remote could not be
  reached, go reports no release version, or there is no knowledge base

70
: an unclassified error

73
: a directory or repository could not be created, or STATE.md is not a link

74
: a write failed

77
: the system refused access

78
: wk.json is missing or incomplete

