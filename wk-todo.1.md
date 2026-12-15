---
title: wk-todo
section: 1
header: user manual
footer: version 0.0.1 2595044
date: 2026-12-15
author: R. S. Doiel
---

# NAME

wk todo — synchronize TODO.md with GitHub issues

# SYNOPSIS

wk todo sync

wk todo diff

wk todo check

# DESCRIPTION

The todo verbs work on the TODO.md in the current directory. They need no
workspace, and take no arguments and no options. They do not give JSON: sync
talks to you as it goes. See "wk help todofile" for what an item and a heading
look like.

sync synchronizes TODO.md with GitHub issues, through gh. GitHub is the source
of truth for synchronized items. If TODO.md does not exist and the repository
has open issues, it is created.

For each "## GitHub [OWNER/REPO]" heading, in file order (a plain "## GitHub"
means the origin remote of the git repository here):

1. Fetch the open issues.
2. Add an open issue that has no item, as an unchecked item.
3. Update an unchecked item whose issue is open: its title and body are
   replaced with GitHub's, so a local edit is overwritten.
4. Check an unchecked item whose issue is closed. The item stays in the list.
5. Close a checked item whose issue is still open, after the closing prompt.
6. Create an issue for an item written "issue #?" and put the number it gets
   in its place.

Items that are not "issue" items, and everything under any other heading, are
local notes and are never changed. Only open issues are added; labels and
comments are not synchronized.

If TODO.md has no "## GitHub" heading, the directory is a git repository whose
origin is on github.com, and that repository has open issues, a plain
"## GitHub" heading is added at the end of the file with the issues under it.
Anywhere else nothing is added.

gh is checked before TODO.md is read, so a missing or logged out gh leaves the
file as it was.

"## Project OWNER/N" synchronizes project number N of OWNER, a user or an
organization, for example "## Project caltechlibrary/6". With an assignee,
"## Project OWNER/N @ASSIGNEE" (a GitHub login, or @me), only the issues
assigned to that person are added; an item already in the file is still
synchronized, whoever it is assigned to.

A project spans repositories, so each item names its repository: "issue
OWNER/REPO#N", or "issue OWNER/REPO#?" to create one. A bare "issue #N" under
a Project heading is an error (exit 65). The six steps above apply. Creating
an issue under a Project heading also adds it to the project (gh project
item-add); if the add fails, the issue and its number are kept, the failure is
counted, and the issue is not added to the project again. Pull requests and
draft items of a project are never added.

Project headings need the project scope on the gh token: read:project (or
project) to read, project to create. Add it with "gh auth refresh -s project".
Sync checks before it reads anything and exits 69 if it is missing.

Before an issue is closed, its number, title and body are written to standard
output, then "add a comment? y/n" is read from standard input. "y" or "yes"
opens the editor (VISUAL, else EDITOR) on a file whose first line is "closing
comment"; what is saved, less that line, is sent with the close. "n", "no", an
empty reply and end of input close with no comment. With no editor set, or an
editor that fails, the message goes to standard error and the question is
asked again. The comment is not kept in TODO.md.

sync prints one line of counts on standard output: added, updated, checked,
closed, created and failed. If a gh call fails part way, sync finishes the
rest, writes TODO.md, prints the counts, reports later failures on standard
error, and exits with the class of the first.

diff says what sync would change, and changes nothing. It reads TODO.md and
asks GitHub, with calls that only read, then stops before anything is written
or sent: TODO.md is not written, no issue is created or closed, and the
closing question is not asked. gh must be logged in, as for sync.

Standard output is empty when nothing would change. Otherwise it is the change
to TODO.md as a unified diff, the file as it is against the file as sync would
write it, and a last line of counts like sync's, starting "diff:". A change
that is not in the file comes after the diff, one line each: "close
OWNER/REPO#N TITLE" for a checked item whose issue is still open, and "create
OWNER/REPO TITLE" for an "issue #?" item (a new issue has no number yet, so
its item shows no change in the diff). Each makes the answer "no".

check reads TODO.md and says whether it can be read and what in it is tied to
GitHub. It changes nothing and does not call gh, so it works offline and
without a login. A plain "## GitHub" heading still needs the origin remote of
the git repository here, which is read locally. It does what sync does before
it sends anything, so a file that passes is one sync can read.

Standard output has one line per "## GitHub" or "## Project" heading, then the
linkage:

    line 5  ## GitHub (rsdoiel/workerkit)  4 linked, 1 new, 2 local
    linkage: 4 linked, 1 new; 2 local items under those headings

linked
: an "issue #N" or "issue OWNER/REPO#N" item

new
: an "issue #?" item, which the next sync creates

local
: a checkbox item under the heading with no "issue" reference, a note sync
  never sends

A file with no linkage prints "linkage: none, sync would send nothing". A TODO
list does not have to link to GitHub, so that is exit 0. A line starting
"note:" names something valid that was probably not meant: a heading such as
"## github" that is not read as a GitHub or Project heading, and a "## GitHub"
or "## Project" heading with no items. A problem is the same error sync gives,
with the line number, and check stops at the first.

# EXIT STATUS

0
: success; a sync that changes nothing, and a diff of a file in step with
  GitHub

1
: diff only: the command ran correctly and the answer is no, sync would change
  something. Nothing is written to standard error.

2
: bad command line, nothing attempted: an argument or an option

65
: TODO.md is malformed: a "## GitHub" or "## Project" heading that does not
  parse, an item under a "## Project" heading that names no repository, or an
  "issue #?" item with no title

66
: TODO.md is missing and sync cannot create it (or the repository has no open
  issues to create it from), or a plain "## GitHub" heading has no origin
  remote to name the repository

69
: gh is not installed, is not authenticated, or GitHub cannot be reached, or
  the gh token lacks the project scope a "## Project" heading needs; the
  message says which

70
: an unclassified error

74
: a read or write failed part way, including a gh call that fails during a
  sync and an issue that was created but could not be added to its project
  (the issue and its number are kept)

