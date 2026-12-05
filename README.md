# workerkit

`wk` is a command line tool for curating a workspace of projects, as listed in
its `Experiments.md` or `Projects.md`.

**Status: concept.** Commands to list projects and to check, clone and update
their repositories, and to keep nested repositories out of the workspace
repository, to create a Go module or program project, to check Go dependencies,
release order and `codemeta.json`, to check a project before a release, and to
start a hand-off, work.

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

## Configuration

The Go commands and `project create` read `wk.json` at the workspace root:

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

The Go commands need only `modulePrefix`.

## Build

```
deno task build
```

The program is written to `bin/wk`.

## Tests

```
deno task test
```

The cases are plain files under `testdata/` and run `wk` as a program. Set
`WK_BIN` to test a built executable instead of `wk.ts`.

## License

See [LICENSE](LICENSE).
