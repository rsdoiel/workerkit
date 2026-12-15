%wk-codemeta(1) user manual | version 0.0.0 60f58ca
% R. S. Doiel
% 2026-12-05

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

