# TODO.md specification

This describes how the `wk todo` verbs read, change and synchronize a `TODO.md` file. The README gives the quick overview; this file is the detail. Items marked **Open** are not decided yet.

## Overview

A `TODO.md` file is CommonMark. `wk todo` reads it as a list of items grouped under headings. Items under a `GitHub` or `Project` heading are synchronized with GitHub issues through the `gh` cli. Everything else is a local note and is never synchronized.

## Items

An item is a list entry with a checkbox.

```markdown
- [ ] Item text
- [x] Checked item text
```

- `- [ ]` is unchecked and `- [x]` is checked.
- The first line is the item's title.
- Indented lines that follow belong to the item. They are indented to line up under the title text, six columns after the `-`, and any indentation is accepted when reading. They hold the item's body, and any child list items.
- An item ends at the next item at the same level, a heading, or the end of the file.
- Anything in the file that is not an item (headings, paragraphs) is preserved as is when `wk todo` rewrites the file.

### GitHub items

An item that is synchronized with a GitHub issue starts with `issue` and a reference after the checkbox.

```markdown
- [ ] issue #1 Prototype the todo cli
      The prototype should contain both a command line DSL and a TUI when completed.
```

The reference forms are:

`issue #N`
: Issue N of the repository named by the enclosing `## GitHub OWNER/REPO` heading.

`issue OWNER/REPO#N`
: Issue N of a named repository. This is the form used under a `## Project` heading, which spans repositories.

`issue #?`
: A new issue that does not exist on GitHub yet (see Creating issues).

For a GitHub item, the title is the issue title and the indented lines are the issue body.

## Headings

A second level heading may name a GitHub source. Items belong to the nearest preceding second level heading.

`## GitHub OWNER/REPO`
: The repository `https://github.com/OWNER/REPO`. Under this heading a bare `issue #N` means issue N of that repository. Each repository heading determines what an issue number means beneath it, so one file can hold several repositories.

`## GitHub`
: With no repository, the repository is taken from the `origin` remote of the git repository in the current directory.

`## Project OWNER/N`
: Project number N of OWNER, a user or an organization. For example `## Project caltechlibrary/6` is `https://github.com/orgs/caltechlibrary/projects/6`. Items under it use the `issue OWNER/REPO#N` form.

`## Project OWNER/N @ASSIGNEE`
: The same project, limited to issues assigned to ASSIGNEE, a GitHub login written with a leading `@`, or `@me` for whoever is logged in to `gh`. For example `## Project caltechlibrary/6 @rsdoiel`. The limit decides which issues are added (see Project headings); it does not stop an item already in the file from being synchronized.

The older spelling `## Project OWNER #N` is not accepted. A heading that begins with the word `Project` and is not one of the two forms above is malformed (exit 65), as is a `## GitHub` heading that is not one of the two forms in its section.

Items under any other heading, or before the first heading, are local. Local items are never sent to or changed from GitHub.

## What is synchronized

- Only open issues are added to the TODO list.
- Closed issues, pull requests and GitHub Project draft items are never added.
- Labels and issue types are not synchronized.
- Comments are not synchronized.

## Synchronization (`wk wk todo sync`)

`wk wk todo sync` runs in the directory that holds `TODO.md`. If `TODO.md` does not exist and the repository has open issues, `wk wk todo sync` creates it, as a `# TODO` title and a plain `## GitHub` heading with the issues under it. If it does not exist and there are no open issues, nothing is created and the exit status is 66.

If `TODO.md` exists but has no `## GitHub` heading, and the directory is in a git repository whose `origin` remote is on github.com, and that repository has open issues, `wk wk todo sync` adds a plain `## GitHub` heading at the end of the file, set off by a blank line, and the open issues under it. Anywhere else (not a git repository, no `origin`, an `origin` on another host, no open issues) it does nothing and says nothing: the file is a plain list. A file that has a `## GitHub` heading, whatever repository it names, never gets a second one.

For each `GitHub` and `Project` heading, in file order:

1. **Fetch.** Retrieve the open issues for the heading with `gh`.
2. **Add.** An open issue with no item under the heading is added as an unchecked item, with the issue title and body.
3. **Update.** An unchecked item whose issue is open on GitHub has its title and indented body replaced with the issue's, when they differ. A checked item is about to close its issue (step 5) and is not updated. GitHub is the source of truth for synchronized items, so a local edit to the title or body of a synchronized item is overwritten.
4. **Check.** An unchecked item whose issue is closed on GitHub is marked checked (`- [x]`) and kept in the list. Its title and body are left as they are. Because closed issues are not in the list of open issues, `wk wk todo sync` looks each unchecked numbered item that is not in the open list up by its number (one `gh issue view` each) to find this out. Checked items are never looked up. An item that names another repository (`issue OWNER/REPO#N`) is looked up by number on every sync, checked or not, since the heading's list does not hold it.
5. **Close.** A checked (`- [x]`) item whose issue is still open closes that issue with `gh`, after the closing prompt (see Closing an issue).
6. **Create.** An item written `issue #?` creates a new issue with `gh issue create`, using the title and the indented body, then the `?` is replaced with the new issue number.

After a sync, the file is rewritten with the changes. Text that `wk todo` did not change is kept as it was, byte for byte, including line endings; a second sync with nothing new changes nothing. The file is written through a temporary file and a rename. A created issue's number is written to the file as soon as the issue exists, so a later failure cannot lose it. One line of counts (added, updated, checked, closed, created, failed) is written to standard output.

### Project headings

A `## Project OWNER/N` heading is synchronized by the same six steps, with these differences.

- **Items name their repository.** A project spans repositories, so every item under the heading uses `issue OWNER/REPO#N`, or `issue OWNER/REPO#?` to create one. A bare `issue #N` or `issue #?` under a Project heading names no repository and is malformed (exit 65, with the line number); nothing is sent to GitHub.
- **Fetch.** The issues of the project are listed with `gh project item-list N --owner OWNER --format json --limit 1000 --query "is:issue is:open"`, with ` assignee:LOGIN` added to the query when the heading names an assignee (`@me` is passed as `assignee:@me`). The query does the work of choosing open issues, because a project item carries no open or closed state. Each item gives the issue's repository (`content.repository`, `OWNER/REPO`), number, title and body, which are the same as `gh issue view` gives, so no further call is needed for an open issue. An item whose `content.type` is not `Issue` (a pull request, a draft item) is dropped, whatever the query returned. Issues are matched by repository and number together, since two repositories in one project can both have an issue 36. If the count the project reports (`totalCount`) is larger than the items returned, the list was cut short and the heading fails with a message, never a partial sync. A heading with an assignee makes the call twice, once as above for every open issue of the project and once with ` assignee:LOGIN` added; the first list is what items are synchronized against, the second decides what is added. A failed list skips that heading, counts a failure, and the other headings go on.
- **Add.** An open issue in the list (the assignee's, for an assignee heading) with no item under the heading, matched by `OWNER/REPO#N`, is added as `- [ ] issue OWNER/REPO#N Title` with its body, ordered by repository and then number.
- **Update, Check, Close.** As for a `GitHub` heading, against the project's list of every open issue (so an assignee never freezes an item that is already in the file: an open issue assigned to someone else is still updated, and closed when its item is checked). An unchecked item whose issue is not in that list is looked up by number with `gh issue view -R OWNER/REPO` to find out whether it was closed. A checked item whose issue is not in the list is left alone and not looked up: the issue is closed, or has left the project.
- **Create.** An item written `issue OWNER/REPO#?` creates the issue in OWNER/REPO with `gh issue create`, adds it to the project with `gh project item-add N --owner OWNER --url URL`, and the `?` is replaced with the number. The number is written to the file as soon as the issue exists. If adding to the project fails, the issue exists and the number is kept; the failure is counted, and the next sync treats the item as any other synchronized item (it is looked up by number) and does not add the issue to the project again.
- **Token scope.** Listing a project needs the `read:project` scope (or `project`) on the `gh` token, and adding an item needs `project`. `gh` reports the scopes of the token in the `X-OAuth-Scopes` header of an API response, so `wk wk todo sync` checks the scope before it reads or changes anything, and only when the file has a `## Project` heading (the write scope only when an item under one is written `issue OWNER/REPO#?`). A missing scope is exit 69 and the message says to run `gh auth refresh -s project`; `TODO.md` is not touched.
- **Several headings.** The same issue may appear under more than one heading. Each heading is synchronized on its own.

### Closing an issue

Before closing an issue, `wk wk todo sync` writes the issue's number, title and body to standard output, then the prompt `add a comment? y/n`, and waits for a reply on standard input.

- `y` or `yes` opens the editor on a temporary file whose first line is `closing comment`. The editor is `VISUAL`, else `EDITOR`, split into words so a value such as `code -w` works (the same rule `kb` uses). What is saved, less that first line if it is still there, is the closing comment sent with `gh issue close --comment`. If the saved comment is empty, the issue is closed with no comment.
- `n`, `no`, an empty reply, or end of input closes the issue with no comment. Any other reply asks again.
- The comment is never written to `TODO.md`.

With neither `VISUAL` nor `EDITOR` set, `wk todo` says so on standard error (`wk: no editor: set VISUAL or EDITOR`), does not open anything, and asks `add a comment? y/n` again, so `n` closes the issue with no comment. If the editor cannot be started or exits with an error, `wk todo` says so on standard error and asks again; what the editor left in the file is not used. An issue is never closed silently without a comment the author asked for. There is no fallback editor. The configuration file that can also name an editor is not part of v0.0.1.

### Creating issues

A new issue is made by writing the item with `#?` in place of the number.

```markdown
- [ ] issue #? Describe the problem
      Details of the problem.
```

The first line after the `issue #?` is the title and the indented lines are the body. The reference is rewritten with the issue number that GitHub assigns, so the item is then an ordinary synchronized item.

### Local items

Local items, such as `- [ ] Revise the draft README.md`, are notes. They are never synchronized, never create issues, and are never changed by `wk wk todo sync`.

### Titles and bodies that look like markup

A GitHub title or body can contain text that CommonMark would read as block markup inside `TODO.md`. `wk todo` handles it when it writes an item.

- **Title.** Leading characters that CommonMark reads as block markup are stripped, repeatedly: one to six `#`, `>`, `-`, `+`, `*`, a number followed by `.`, and a leading `[ ]` or `[x]`, along with the spaces after them. A marker that is not followed by a space (`-foo`, `#42 fix`, `*em*`, `1.5`) is not markup and stays; `>` is markup with or without a space. The title is always one line: line breaks become single spaces. Sync compares titles after stripping, so an item is not reported as changed on every run.
- **Body.** Body lines are written at the normal continuation indent (six columns), with blank lines at the start and end of the body dropped. A body line whose first character after any indentation is `#`, `>`, `-`, `+`, `*` or a number followed by `.` is indented four more columns (ten in all), so it stays a plain continuation of the item and does not become a heading or a child item. Lines inside a fenced code block are not changed.
- When reading a synchronized item, the four extra columns are taken off again, so the body compares equal to GitHub's and the indent never accumulates. A checkbox line indented ten columns or more, or inside a fenced block, is part of the body and not a child item; a child item at the normal six columns is kept through a sync. Long lines are not wrapped.

### Open

None.

## Checking and comparing (`wk wk todo check`, `wk wk todo diff`)

Two verbs that change nothing. Neither writes `TODO.md`, creates or closes an
issue, or asks the closing question. No options.

### `wk wk todo check`

Answers: can `wk todo` read this file, and what in it is tied to GitHub?

It reads `TODO.md` in the current directory and does what `wk wk todo sync` does
before it sends anything (the same reading of headings and items, the same
rules for a plain `## GitHub` and for `issue #?` with no title). It does not
call `gh`, so it works offline and without a login. A plain `## GitHub` still
needs the `origin` remote of the git repository here, which is read locally.

On success it writes one line per `## GitHub` and `## Project` heading, then a
total, to standard output:

```
line 12  ## GitHub rsdoiel/todo      4 linked, 1 new, 2 local
line 31  ## Project caltechlibrary/6 @me   3 linked, 0 new, 0 local
linkage: 7 linked, 1 new; 2 local items under those headings
```

- *linked* is an `issue #N` or `issue OWNER/REPO#N` item, *new* is `issue #?`,
  and *local* is a checkbox item under the heading with no `issue` reference
  (a note that sync never sends).
- A plain `## GitHub` shows the repository it resolved to.
- With no `GitHub` or `Project` heading, or none with a linked or new item, the
  last line is `linkage: none, sync would send nothing`.

Notes, one line each, for things that are valid but probably not meant:
a heading such as `## github` or `## Github` that is not read as a GitHub
heading, and a `## GitHub` or `## Project` heading with no items.

A problem is the same error `wk wk todo sync` gives, with the line number, and the
verb stops at the first one.

| Exit | When |
|---|---|
| 0 | the file parses and resolves. A TODO list does not have to link to GitHub, so a file with no linkage is 0 and the output says so |
| 2 | an argument was given |
| 65 | the file is malformed (a heading that does not parse, a bare `issue #N` under a Project heading, `issue #?` with no title) |
| 66 | `TODO.md` is missing, or a plain `## GitHub` has no `origin` remote |

### `wk wk todo diff`

Answers: what would `wk wk todo sync` change?

It runs the sync's reading and decisions against GitHub, using only calls that
read (`gh issue list`, `gh issue view`, `gh project item-list`), and then
stops before anything is written or sent. It needs `gh` logged in, as sync does,
and fails the same way (69) when it is not.

Standard output has two parts, and nothing at all when nothing would change.

1. The change to `TODO.md`, as a unified diff of the file as it is against the
   file as sync would write it (added issues, replaced titles and bodies,
   newly checked items).
2. The changes on GitHub, which are not in the file, one line each:
   `close o/r#4 Title` for a checked item whose issue is open, and
   `create o/r Title` for an `issue #?` item. A new issue has no number yet, so
   the diff shows its item unchanged.

When anything would change, a last line gives the same counts `wk wk todo sync` prints, as `diff:` in place of
`sync:`.

A failed `gh` call is reported as in sync, and the diff covers what could be
read.

| Exit | When |
|---|---|
| 0 | `TODO.md` is in step with GitHub: sync would change nothing |
| 1 | the answer is no: sync would change something |
| 2 | an argument was given |
| 65, 66, 69, 70, 74 | as for `wk wk todo sync`; every other error follows the exit status table below |

Exit 1 is the "ran correctly, answer is no" status the exit-status page already
reserves, and matches `diff(1)`, so a script can ask `wk wk todo diff` whether a sync
is needed.

### Building it

- `check` is `resolve` (already a step of `wk wk todo sync`) plus a count over the sections; no change to sync.
- `diff` runs `Syncer.Run` with a client that forwards the read calls and records, but does not make, the write calls (`Close`, `Create`, `project item-add`). The closing prompt and the file save are skipped, and the result is compared with the original bytes.

## Exit status

`wk todo` follows the workspace exit-code convention in `~/Laboratory/CODING.md`.

| Code | Class | When |
|------|-------|------|
| 0 | `ok` | The command succeeded. A sync that changes nothing is 0. |
| 1 | `negative` | The command ran correctly and the answer is no: `wk wk todo diff` finds that a sync would change something (and, for a future `search`, no matches). |
| 2 | `usage` | Bad command line, nothing attempted: unknown verb or option, wrong argument count. |
| 65 | `data` | `TODO.md` is malformed, for example a `## GitHub` or `## Project` heading that does not parse, an item under a `## Project` heading that names no repository, or an `issue #?` item with no title. |
| 66 | `no_input` | `TODO.md` is missing and sync cannot create it (or has no open issues to create it from), or a plain `## GitHub` heading has no `origin` remote to name the repository. |
| 69 | `unavailable` | `gh` is not installed, `gh` is not authenticated, GitHub cannot be reached, or the `gh` token lacks the `project` scope that a `## Project` heading needs. |
| 70 | `internal` | A bug, or an error nothing classified. |
| 74 | `io` | A read or write failed part way, including a `gh` call that fails during a sync, and an issue created under a `## Project` heading that could not be added to its project (the issue and its number are kept). |
| 78 | `config` | The configuration file is present but wrong. |

### Errors

- An error is one plain line on standard error, prefixed with the tool name, for example `wk: gh is not installed`.
- The message says which case it is: `gh` not installed, `gh` not authenticated (with a hint to run `gh auth login`), GitHub unreachable or the login no longer valid, or the token missing a project scope (with a hint to run `gh auth refresh -s project`). All four exit 69. A `gh` call that does not finish in 60 seconds counts as unreachable.
- Errors are classified where they happen, with wrapped sentinel errors. `gh` not installed is found with `exec.LookPath`, and not authenticated with `gh auth token`, which reads only local state. `gh` has no exit code that tells an unreachable GitHub from a login that no longer works, so a login that `gh auth status` cannot verify is one case, reported as unreachable or no longer valid. The code never matches the text of `gh`'s messages.
- `wk wk todo sync` checks for `gh` and for authentication before it reads or changes anything. If either check fails, `TODO.md` is not touched.
- If a `gh` call fails part way through a sync, the sync finishes the work it can, writes the file, prints the counts of what was and was not done, and exits with the class of the first failure (74 for a failed call). The first failure is the error line; later ones are one line each on standard error. It never exits 0 with failures. An open-issue list of 1000 or more is a failure, not a quiet cut-off.

## Editing rules

The same rules apply whether an item is changed by one verb or another.

- Editing a GitHub item changes the local text only. The change reaches GitHub only through checking the item (which closes the issue). A later `wk wk todo sync` replaces the title and body with GitHub's.
- Deleting a GitHub item removes it from `TODO.md` only. The issue stays open on GitHub, so the next `wk wk todo sync` adds it again.
- Checking or unchecking an item changes `[ ]` and `[x]` only.
- An item and its child items move and delete together.

## Not covered here

The command line verbs and their arguments, and the configuration file are described in the README. This file covers only how `TODO.md` is read and written.
