---
title: wk-handoff
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk handoff — the hand-offs of a workspace

# SYNOPSIS

wk handoff new SLUG [PROJECT|workspace]

# DESCRIPTION

handoff new writes YYYYMMDD-SLUG.md, dated today, in the hand-off directory of
a project under agents/projects, or of the workspace under agents. Without a
scope it takes the project containing the current directory. SLUG is lowercase
letters and digits, joined by - or .

The State Recap is copied from the file STATE.md points at, which is named as
previous, and the Session Log is left to be written, as are the model and a
better title. The author is $USER.

STATE.md is then pointed at the new file. It shows the old State Recap until
you edit it. A first hand-off has nothing to carry forward and is not linked:
write its State Recap and run the same command again.

An existing hand-off is never overwritten. A STATE.md that is not a symbolic
link (73), that points at nothing (66) or at a file without a State Recap (65)
stops the command before anything is written.

