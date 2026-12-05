# Makefile for workerkit. Written for this project and kept by hand. No target
# commits, tags or pushes.

PACKAGE = workerkit
PROGRAM = wk
VERSION = $(shell grep '"version":' codemeta.json | cut -d\" -f 4)
PREFIX = $(HOME)

# The flags of "deno task build". Without --include a built wk lacks its
# templates; without --quiet it reports programs missing from PATH on each run.
COMPILE = --quiet --allow-read --allow-write --allow-env --allow-run=git,go,cmt,kb --include templates

# The manual pages are the help text of the sources.
HELP = deno run --config deno.json wk.ts help

# Without these, pandoc turns --option into a dash and reads [NAME] as a link
# to the NAME heading.
PANDOC_FROM = markdown-smart-implicit_header_references

ARCHIVES = dist/Linux-x86_64 dist/Linux-aarch64 dist/macOS-x86_64 \
	dist/macOS-arm64 dist/Windows-x86_64 dist/Windows-arm64

build:
	deno task build

test:
	deno task test

# The files derived from codemeta.json. Commit them before "make release".
generate:
	cmt codemeta.json version.ts about.md CITATION.cff
	$(MAKE) installers help-pages

installers:
	sed 's/^VERSION="[0-9][^"]*"$$/VERSION="$(VERSION)"/' installer.sh >installer.sh.tmp
	cat installer.sh.tmp >installer.sh
	sed 's/\[String\]\$$VERSION = "[0-9][^"]*"/[String]$$VERSION = "$(VERSION)"/' installer.ps1 >installer.ps1.tmp
	cat installer.ps1.tmp >installer.ps1
	rm installer.sh.tmp installer.ps1.tmp

# wk.1.md and one wk-TOPIC.1.md for each topic wk help index lists.
help-pages:
	$(HELP) >$(PROGRAM).1.md
	set -e; index=$$($(HELP) index); \
	for t in $$(printf '%s\n' "$$index" | grep -E '^[a-z]+$$'); do \
		$(HELP) $$t >$(PROGRAM)-$$t.1.md; \
	done

man:
	rm -rf man
	mkdir -p man/man1
	set -e; for f in $(PROGRAM).1.md $(PROGRAM)-*.1.md; do \
		pandoc $$f --from $(PANDOC_FROM) --to man -s -o man/man1/$${f%.md}; \
	done

check-release:
	deno run --config deno.json --allow-read --allow-env --allow-run=git,go wk.ts release check $(PACKAGE)

# The archives of every platform, in dist/. Windows and macOS are untested.
dist: clean-dist $(ARCHIVES)

clean-dist:
	rm -rf dist

dist/Linux-x86_64: TARGET = x86_64-unknown-linux-gnu
dist/Linux-aarch64: TARGET = aarch64-unknown-linux-gnu
dist/macOS-x86_64: TARGET = x86_64-apple-darwin
dist/macOS-arm64: TARGET = aarch64-apple-darwin
dist/Windows-x86_64: TARGET = x86_64-pc-windows-msvc
dist/Windows-arm64: TARGET = aarch64-pc-windows-msvc
dist/Windows-x86_64 dist/Windows-arm64: EXT = .exe

$(ARCHIVES): man
	rm -rf dist/stage/$(@F) dist/$(PACKAGE)-v$(VERSION)-$(@F).zip
	mkdir -p dist/stage/$(@F)/bin
	cp LICENSE codemeta.json CITATION.cff about.md README.md INSTALL*.md $(PROGRAM)*.1.md dist/stage/$(@F)/
	cp -R man dist/stage/$(@F)/
	deno compile $(COMPILE) --target $(TARGET) --output dist/stage/$(@F)/bin/$(PROGRAM)$(EXT) wk.ts
	cd dist/stage/$(@F) && zip -qr ../../$(PACKAGE)-v$(VERSION)-$(@F).zip .
	rm -rf dist/stage

release: check-release test dist
	@printf '\nready; run ./release.bash\n\n'

install: build man
	mkdir -p $(PREFIX)/bin $(PREFIX)/man/man1
	cp bin/$(PROGRAM) $(PREFIX)/bin/
	cp man/man1/* $(PREFIX)/man/man1/

uninstall:
	rm -f $(PREFIX)/bin/$(PROGRAM)
	rm -f $(PREFIX)/man/man1/$(PROGRAM).1 $(PREFIX)/man/man1/$(PROGRAM)-*.1

clean:
	rm -rf bin dist man

.PHONY: build test generate installers help-pages man check-release dist \
	clean-dist $(ARCHIVES) release install uninstall clean
