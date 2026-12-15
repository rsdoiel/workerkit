---
title: wk-todofile
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk todofile — what an item and a heading in TODO.md look like

# SYNOPSIS

- [ ] issue #? TITLE

## GitHub [OWNER/REPO]

## Project OWNER/N [@ASSIGNEE]

# DESCRIPTION

An item is a Markdown checkbox line. To add a new GitHub issue, write an item
whose reference is "issue #?" under a "## GitHub" heading in TODO.md, then run
"wk todo sync" from the directory that holds TODO.md, with gh logged in:

    ## GitHub

    - [ ] issue #? Make the manual say what an item looks like
          The body is the lines after the title, indented to line up under
          the title text.

          A blank line inside the body is kept.

After the sync the "?" is replaced by the number GitHub assigns:

    - [ ] issue #7 Make the manual say what an item looks like

The title is on the checkbox line. An "issue #?" item with no title is an
error (exit 65). The title is sent as written, on one line, with no markup
removed, so write it as plain text.

The body is the lines after it, indented to line up under the title text, six
columns after the "-"; any indent is accepted when a file is read. Blank lines
at the start and the end of a body are dropped. A body line that begins with
"#", ">", "-", "+", "*" or a number and a period is written four columns
deeper so it stays body text and is not read as a heading, a list or a child
item; that extra indent is taken off again on the next read.

A new issue's body stops at the first checkbox item nested under the item,
that is a "- [ ]" or "- [x]" line indented less than ten columns. That
checkbox and everything after it are not sent: they stay in TODO.md as your own
sub-tasks, and a sync keeps them. To put a task list in the issue body, write
those lines at ten columns or more, or inside a fenced code block.

After the first sync the item is an ordinary synchronized item. GitHub is the
source of truth for it, so a later edit to its title or body in TODO.md is
overwritten by GitHub's text on the next sync. Edit the issue on GitHub, or
edit the item before the first sync. Checking the box, "- [x]", closes the
issue on the next sync, after the closing-comment prompt (see "wk help todo").

Two headings say which items sync sends to GitHub. Items under any other
heading are local notes and are never changed, and nothing outside these
headings is ever sent.

"## GitHub" with no name means the origin remote of the git repository in the
current directory (exit 66 if it has none). "## GitHub OWNER/REPO" names the
repository, for example "## GitHub rsdoiel/workerkit". Items under it are
written "issue #N", or "issue #?" to create one.

"## Project OWNER/N" synchronizes project number N of OWNER, a user or an
organization. Each item names its repository: "issue OWNER/REPO#N", or "issue
OWNER/REPO#?" to create one, and "issue #?" there is an error (exit 65).
"## Project OWNER/N @ASSIGNEE" adds only the issues assigned to that GitHub
login, or to you with @me. The gh token needs the project scope.

A heading that does not parse is an error (exit 65).

# EXIT STATUS

65
: an "issue #?" item with no title, "issue #?" under a "## Project" heading,
  or a heading that does not parse

66
: a plain "## GitHub" heading in a directory with no origin remote

