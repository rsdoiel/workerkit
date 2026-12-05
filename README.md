# workerkit

`wk` is a command line tool for curating a workspace of projects, as listed in
its `Experiments.md` or `Projects.md`.

**Status: concept.** Commands to list projects and to check, clone and update
their repositories, and to keep nested repositories out of the workspace
repository, work.

```
wk help [TOPIC]
wk project list
wk project show [NAME]
wk repo status [NAME]
wk repo clone [NAME...]
wk repo pull [NAME...]
wk repo ignore [--write]
```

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
