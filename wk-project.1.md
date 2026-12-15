---
title: wk-project
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk project — the projects of a workspace

# SYNOPSIS

wk project list

wk project show [NAME]

wk project create NAME go module|cli [--description TEXT] [--section NAME]

# DESCRIPTION

project list
: names in the order listed

project show
: name, section, url, directory, version, status, languages, records and
  description; "-" marks a value that is absent. The records are the project's
  directory under agents/projects. Without NAME it shows the project
  containing the current directory.

Neither changes anything.

project create makes NAME/ a Git repository with codemeta.json, LICENSE,
README.md, .gitignore, go.mod, NAME.go and NAME_test.go, and has cmt write
version.go and CITATION.cff. It ignores NAME/ in the workspace repository, adds
the project to the knowledge base with kb, writes its overview and row under
agents/projects, and lists it in the project list.

The cli kind is a module with a program: it also adds cmd/NAME/main.go,
internal/cli/cli.go and its test. The program has --help, --version and
--license. Nothing is added beside a program of another layout: other Go files
in cmd/NAME or internal/cli, or a main.go without cli.go. A root of package
main is refused.

A root package not named NAME is refused when version.go or NAME.go would be
written beside it.

It never overwrites a file, so it adopts an existing directory, and running it
again finishes what is missing. Source files are not added to a directory that
has Go sources. Without --description, the one in codemeta.json is used.

NAME is lowercase letters, digits and _, starting with a letter, and not a Go
keyword, main or workspace. Everything is checked before anything is written,
including that git, go, cmt and kb run and that the workspace has a knowledge
base. A later failure leaves what was done, except that the files a failing cmt
was asked for are removed. Each item is printed as created, updated or kept. It
does not commit, push or create a repository on a host.

