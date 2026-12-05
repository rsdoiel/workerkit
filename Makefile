# Makefile for workerkit. Written for this project and kept by hand.

PROGRAM = wk

# The manual pages are the help text of the sources.
HELP = deno run --config deno.json wk.ts help

# Without these, pandoc turns --option into a dash and reads [NAME] as a link
# to the NAME heading.
PANDOC_FROM = markdown-smart-implicit_header_references

# wk.1.md and one wk-TOPIC.1.md for each topic wk help index lists.
help-pages:
	$(HELP) >$(PROGRAM).1.md
	set -e; index=$$($(HELP) index); \
	for t in $$(printf '%s\n' "$$index" | grep -E '^[a-z]+$$'); do \
		$(HELP) $$t >$(PROGRAM)-$$t.1.md; \
	done

man:
	mkdir -p man/man1
	set -e; for f in $(PROGRAM).1.md $(PROGRAM)-*.1.md; do \
		pandoc $$f --from $(PANDOC_FROM) --to man -s -o man/man1/$${f%.md}; \
	done

.PHONY: help-pages man
