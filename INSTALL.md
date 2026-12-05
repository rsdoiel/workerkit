# Installing workerkit

The program is `wk`. It is a prototype, **tried on Linux only: the macOS and
Windows releases are untested.**

## What wk needs

`wk` runs other programs, which must be on `PATH`: `git`, and for some commands
`go`, [`cmt`](https://github.com/caltechlibrary/CMTools) and
[`kb`](https://github.com/rsdoiel/knowledge). See the table in
[README.md](README.md#requirements).

## Quick install

Linux and macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/rsdoiel/workerkit/main/installer.sh | sh
```

This puts `wk` in `$HOME/bin` and its manual pages in `$HOME/man`. If
`$HOME/bin` is not on your `PATH`, it adds a line to `.bashrc` and `.zshrc`.

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/rsdoiel/workerkit/main/installer.ps1 | iex
```

To install another release, set `PKG_VERSION` to its version number first.

## By hand

Download the archive for your system from the
[releases page](https://github.com/rsdoiel/workerkit/releases), check it against
the checksums file there, and copy `bin/wk` (`bin\wk.exe` on Windows) to a
directory on your `PATH`. The manual pages are in `man/man1/`.

On macOS or Windows the system may refuse to run an unsigned program; see
[INSTALL_NOTES_macOS.md](INSTALL_NOTES_macOS.md) and
[INSTALL_NOTES_Windows.md](INSTALL_NOTES_Windows.md).

## From source

You need [Deno](https://deno.com/) 2.9 or later, Make and
[Pandoc](https://pandoc.org/).

```sh
git clone https://github.com/rsdoiel/workerkit
cd workerkit
make test
make install
```
