
# Action Items

- [ ] Warn when a command-line program does not follow the options-and-verbs
      practice (CODING.md in the workspace, "Command-line options and verbs"):
      a program without -h/--help, -v/--version and -l/--license, or one that
      takes verbs without the help, version and license verbs.
- [ ] Document what I expect from a Makefile so Workerkit can check for conformance based on the type of project, example `make check-release`, `make install`, `make uninstall`, `make save`

## GitHub

- [ ] issue #1 The todo cli should be folded into workerkit
      Workerkit's kb should have a verb taking over the
      function of the todo cli. This way a single tool
      could replace two separate cli.
- [ ] issue #2 Bring wk into the options-and-verbs practice for command line programs
      A command line program has the options -h/--help, -v/--version and
      -l/--license. A program that takes verbs also has the verbs help, version
      and license, each doing what its option does. wk should follow this
      itself, and the program that "wk project create NAME go cli" writes
      should follow it too: today it takes no verbs and rejects -help,
      -version and -license.
- [ ] issue #? Pickup the what CMTools used to do
      CMTools is a depricated project. I would like to phase out using
      it in my personal projects. I would like to have the `wk` command
      support the generation ability of CMTools' `cmt` cli with the
      necessary fixes in the generated check to match my current
      development practices. Example, the version.go generated should
      match `go fmt version.go` correctly.
