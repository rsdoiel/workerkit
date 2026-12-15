%wk-deps(1) user manual | version 0.0.1 2595044
% R. S. Doiel
% 2026-12-15

# NAME

wk deps — requirements on your own Go modules

# SYNOPSIS

wk deps check [NAME...]

# DESCRIPTION

deps check compares each requirement on a module under modulePrefix (see "wk
help") with that module's latest release: the highest version tag, without a
pre-release part, that its repository has. It asks the host over https and
changes nothing. A newer version, such as a pseudo-version, counts as ahead.

It prints tab-separated directory, required module, version, latest release and
status: current, ahead, stale, unreleased, replaced or unknown. Without NAME it
lists only stale, replaced and unknown requirements; naming projects lists all
of theirs. Commands that would bring stale ones up to date go to standard
error. The exit status is 1 if anything is stale.

