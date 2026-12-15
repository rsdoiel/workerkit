
# Release Notes

## v0.0.1 (2026-12-15)

First Go release. `wk` was a Deno and TypeScript prototype; it is now a Go
program with the same output on the author's workspace, built with
`CGO_ENABLED=0` for Linux, macOS and Windows.

- New: `wk todo sync`, `wk todo diff` and `wk todo check`, merged from the
  separate `todo` program, which is superseded and archived. They work on the
  `TODO.md` in the current directory and need no workspace. Help topics `todo`
  and `todofile`; `TODO_SPEC.md` came with them.
- Changed: `help`, `version` and `license` are verbs. Help topic names are
  letters only.
- Changed: `--version` shows the release hash; JSON parse errors use Go's
  wording; `wk todo` usage errors read `too many arguments for todo sync`.
- Tested on Linux only. The macOS and Windows binaries build but have not been
  run. `go test -race` has not been run (not possible on a Raspberry Pi kernel).
