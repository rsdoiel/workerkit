---
title: wk-codemeta
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk codemeta — codemeta.json and go.mod

# SYNOPSIS

wk codemeta sync [NAME...] [--write]

# DESCRIPTION

codemeta sync reports where softwareRequirements differs from go.mod: the Go
version and each direct requirement on a module under modulePrefix. An indirect
requirement is updated if listed and never added; nothing is removed. A "Go >="
entry in programmingLanguage follows the Go version.

It prints tab-separated directory, add or update, member, old value and new
value, and exits 1 if there are any. With --write it rewrites only the members
that differ, and names the cmt command that regenerates derived files.

A missing codemeta.json is warned about, but is an error at the root of a
project named.

