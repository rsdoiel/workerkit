package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rsdoiel/workerkit"
)

func TestVersionAndLicenseVerbs(t *testing.T) {
	for _, pair := range [][2]string{{"version", "--version"}, {"license", "--license"}} {
		code, verb, _ := run(pair[0])
		code2, option, _ := run(pair[1])
		if code != 0 || code2 != 0 || verb == "" || verb != option {
			t.Errorf("wk %s: %d %q, but %s: %d %q", pair[0], code, verb, pair[1], code2, option)
		}
		code, out, errs := run(pair[0], "extra")
		if code != 2 || out != "" || errs != "wk: "+pair[0]+" takes no arguments\n" {
			t.Errorf("wk %s extra: %d %q %q", pair[0], code, out, errs)
		}
	}
	// Only --json applies to them.
	if code, _, errs := run("version", "--write"); code != 2 || !strings.Contains(errs, "--write") {
		t.Errorf("version --write: %d %q", code, errs)
	}
}

func TestHelpVerb(t *testing.T) {
	code, out, _ := run("help")
	header := "---\ntitle: wk\nsection: 1\nheader: user manual\nfooter: version " + workerkit.Version + " " + workerkit.ReleaseHash + "\n"
	if code != 0 || !strings.HasPrefix(out, header) || !strings.Contains(out, "project list") {
		t.Errorf("wk help: %d %q", code, out)
	}
	code, out, _ = run("help", "index")
	if code != 0 || !strings.Contains(out, "\nproject\n: ") {
		t.Errorf("wk help index: %d %q", code, out)
	}
	code, out, _ = run("help", "repo")
	if code != 0 || !strings.HasPrefix(out, "---\ntitle: wk-repo\nsection: 1\n") || !strings.Contains(out, "repo status") {
		t.Errorf("wk help repo: %d %q", code, out)
	}
	code, out, errs := run("help", "nosuch")
	if code != 2 || out != "" || errs != "wk: no help topic nosuch\n" {
		t.Errorf("wk help nosuch: %d %q %q", code, out, errs)
	}
}

func TestHelpOption(t *testing.T) {
	_, main, _ := run("help")
	_, repo, _ := run("help", "repo")
	for args, want := range map[string]string{
		"--help":         main,
		"-h":             main,
		"repo --help":    repo,
		"repo status -h": repo,
		"frob --help":    main,
	} {
		code, out, _ := run(strings.Fields(args)...)
		if code != 0 || out != want {
			t.Errorf("wk %s: %d, wrong page", args, code)
		}
	}
}

// Every topic the index lists has a page, and every page is listed.
func TestIndexListsEveryTopic(t *testing.T) {
	_, index, _ := run("help", "index")
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^([a-z]+)\n: `).FindAllStringSubmatch(index, -1) {
		listed[m[1]] = true
		if _, ok := topics[m[1]]; !ok {
			t.Errorf("index lists %s, which has no page", m[1])
		}
	}
	for name := range topics {
		if name != "" && !listed[name] {
			t.Errorf("topic %s is not in the index", name)
		}
	}
}

// pages is every page wk help prints, by manual page file name.
func pages(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	_, found["wk.1"], _ = run("help")
	for name := range topics {
		if name != "" {
			_, found["wk-"+name+".1"], _ = run("help", name)
		}
	}
	return found
}

func TestManualPagesAreWhatHelpPrints(t *testing.T) {
	root := filepath.Join("..", "..")
	matches, _ := filepath.Glob(filepath.Join(root, "wk*.1.md"))
	var have []string
	printed := pages(t)
	for _, m := range matches {
		have = append(have, strings.TrimSuffix(filepath.Base(m), ".md"))
	}
	if len(have) != len(printed) {
		t.Errorf("pages in the repository %v, from wk help %d", have, len(printed))
	}
	for name, text := range printed {
		b, err := os.ReadFile(filepath.Join(root, name+".md"))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if string(b) != text {
			t.Errorf("%s.md is stale: run make help-pages", name)
		}
	}
}

func TestMakeManRendersEveryPage(t *testing.T) {
	for _, tool := range []string{"make", "pandoc", "man"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	root := filepath.Join("..", "..")
	printed := pages(t)
	files := []string{"Makefile"}
	for name := range printed {
		files = append(files, name+".md")
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("make", "man")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make man: %v\n%s", err, out)
	}
	squeeze := regexp.MustCompile(`\s+`)
	token := regexp.MustCompile(`\[[^\]\n]+\]|--[a-z]+`)
	for name, text := range printed {
		show := exec.Command("man", "--warnings", "--nh", "--nj", "-l", filepath.Join(dir, "man", "man1", name))
		show.Dir = dir
		show.Env = append(os.Environ(), "MANWIDTH=200", "LC_ALL=C.UTF-8")
		var stderr strings.Builder
		show.Stderr = &stderr
		out, err := show.Output()
		if err != nil || stderr.String() != "" {
			t.Errorf("%s: %v, warnings: %s", name, err, stderr.String())
		}
		rendered := squeeze.ReplaceAllString(string(out), " ")
		for _, tok := range token.FindAllString(text, -1) {
			if !strings.Contains(rendered, tok) {
				t.Errorf("%s lost %s", name, tok)
			}
		}
	}
}
