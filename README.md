# workerkit

`wk` is a command line tool for curating a workspace of projects, as listed in
its `Experiments.md` or `Projects.md`.

**Status: wip.** Its commands may still change. It lists projects;
reports, clones and updates their repositories; keeps nested repositories out of
the workspace repository; creates Go module and program projects; checks Go
dependencies, release order and `codemeta.json`; checks a project before a
release; starts hand-offs; and synchronizes a `TODO.md` with GitHub issues. It has
been tried on Linux only.

```
wk help [TOPIC]
wk project list
wk project show [NAME]
wk project create NAME go module|cli [--description TEXT] [--section NAME]
wk repo status [NAME]
wk repo clone [NAME...]
wk repo pull [NAME...]
wk repo ignore [--write]
wk deps check [NAME...]
wk release order
wk release check [NAME]
wk codemeta sync [NAME...] [--write]
wk handoff new SLUG [PROJECT|workspace]
wk todo sync
wk todo diff
wk todo check
```

`wk help` describes the commands, and `wk help index` lists its topics. The same
text is in `wk.1.md` and the `wk-TOPIC.1.md` files.

See [INSTALL.md](INSTALL.md) to install it.

## Requirements

`wk` runs other programs, which must be on `PATH`:

| Program | Needed by |
|---|---|
| `git` | `repo`, `deps check`, `release`, `project create` |
| `go` | `release check` of a Go project, `project create` |
| [`gh`](https://cli.github.com/) | `todo sync`, `todo diff` |
| [`cmt`](https://github.com/caltechlibrary/CMTools) | `project create` |
| [`kb`](https://github.com/rsdoiel/knowledge), with a knowledge base in the workspace | `project create` |

Building from source needs [Go](https://go.dev/) 1.27.4 or later.

## TODO.md

The `todo` verbs work on the `TODO.md` in the current directory, in or out of a
workspace. They came from the separate `todo` program, which is superseded by
them. [TODO_SPEC.md](TODO_SPEC.md) is the specification, and `wk help todo` and
`wk help todofile` say how to use it.

## Configuration

The `deps`, `release` and `codemeta` commands and `project create` read
`wk.json` at the workspace root:

```json
{
  "modulePrefix": "github.com/NAME/",
  "copyrightHolder": "A. Author",
  "author": [{ "type": "Person", "givenName": "A.", "familyName": "Author" }],
  "license": "https://www.gnu.org/licenses/agpl-3.0.txt",
  "licenseFile": "templates/license.txt",
  "section": "Tools"
}
```

`licenseFile` is a file in the workspace holding the full text of the license.
The `deps`, `release` and `codemeta` commands need only `modulePrefix`.

## Build

```
make build
```

The program is written to `bin/wk`.

```
make help-pages
make man
```

`make help-pages` rewrites the `.1.md` files from the help text; a test fails
while they differ. `make man` renders them with
[Pandoc](https://pandoc.org/) into `man/man1/`.

## Releasing

Set the version, release notes and dates in `codemeta.json`, then:

```
make generate     # derived files, installers and manual pages
git commit, git push
make release      # release check, tests, and the archives in dist/
./release.bash    # asks, then drafts the release on GitHub
```

## Website

The documentation is a Markdown site, also built as HTML, for GitHub Pages at
<https://rsdoiel.github.io/workerkit/>.

```
make website      # HTML pages, index.md, .nojekyll and .well-known/toc.opml
make publish      # runs publish.bash, which commits, pushes and merges into gh-pages
```

`website.mak` lists the pages by name; `site_test.go` fails when a page is
missing from the list or a built file is out of date. `website.ps1` and
`publish.ps1` are the PowerShell versions and have not been run.

## Tests

```
make test
```

The cases are plain files under `testdata/` and run `wk` as a program. Set
`WK_BIN` to test a built executable instead.

## License

See [LICENSE](LICENSE).
