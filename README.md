# workerkit

`wk` is a command line tool for curating a workspace of projects, as listed in
its `Experiments.md` or `Projects.md`.

**Status: concept.** This is a prototype in Deno and TypeScript, to be ported to
Go once its commands have settled, and they may still change. It lists projects;
reports, clones and updates their repositories; keeps nested repositories out of
the workspace repository; creates Go module and program projects; checks Go
dependencies, release order and `codemeta.json`; checks a project before a
release; and starts hand-offs. It has been tried on Linux only.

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
| [`cmt`](https://github.com/caltechlibrary/CMTools) | `project create` |
| [`kb`](https://github.com/rsdoiel/knowledge), with a knowledge base in the workspace | `project create` |

Building from source needs [Deno](https://deno.com/) 2.9 or later.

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
deno task build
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

## Tests

```
deno task test
```

The cases are plain files under `testdata/` and run `wk` as a program. Set
`WK_BIN` to test a built executable instead of `wk.ts`.

## License

See [LICENSE](LICENSE).
