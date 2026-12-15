package workerkit

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	root := t.TempDir()
	if _, err := LoadConfig(root); AsFailure(err).Code != 78 || !strings.Contains(err.Error(), "no wk.json") {
		t.Errorf("missing file: %v", err)
	}
	for text, want := range map[string]string{
		`{"modulePrefix":"github.com/me"}`:  "github.com/me/",
		`{"modulePrefix":"github.com/me/"}`: "github.com/me/",
		`{"modulePrefix":"x/","unknown":1}`: "x/",
	} {
		mkfile(t, filepath.Join(root, "wk.json"), text)
		if c, err := LoadConfig(root); err != nil || c.ModulePrefix != want {
			t.Errorf("%s: %+v, %v", text, c, err)
		}
	}
	for _, bad := range []string{`{`, `{}`, `{"modulePrefix":""}`, `{"modulePrefix":3}`, `[]`} {
		mkfile(t, filepath.Join(root, "wk.json"), bad)
		if _, err := LoadConfig(root); AsFailure(err).Code != 78 {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func TestLoadProjectConfig(t *testing.T) {
	root := t.TempDir()
	write := func(doc string) { mkfile(t, filepath.Join(root, "wk.json"), doc) }
	mkfile(t, filepath.Join(root, "license.txt"), "LICENSE TEXT\n")
	write(`{"modulePrefix":"x/","copyrightHolder":"A","author":[{"type":"Person"}],"license":"https://l","licenseFile":"license.txt","section":"Tools"}`)
	c, err := LoadProjectConfig(root)
	if err != nil || c.CopyrightHolder != "A" || c.License != "https://l" || c.LicenseText != "LICENSE TEXT\n" ||
		c.Section != "Tools" || len(c.Author) != 1 || c.ModulePrefix != "x/" {
		t.Fatalf("got %+v, %v", c, err)
	}
	write(`{"modulePrefix":"x/","copyrightHolder":"A","author":[{}],"license":"https://l","licenseFile":"license.txt"}`)
	if c, err := LoadProjectConfig(root); err != nil || c.Section != "" {
		t.Errorf("no section: %+v, %v", c, err)
	}
	for name, doc := range map[string]string{
		"copyrightHolder": `{"modulePrefix":"x/","author":[{}],"license":"l","licenseFile":"license.txt"}`,
		"author":          `{"modulePrefix":"x/","copyrightHolder":"A","author":[],"license":"l","licenseFile":"license.txt"}`,
		"license":         `{"modulePrefix":"x/","copyrightHolder":"A","author":[{}],"licenseFile":"license.txt"}`,
		"licenseFile":     `{"modulePrefix":"x/","copyrightHolder":"A","author":[{}],"license":"l"}`,
		"section":         `{"modulePrefix":"x/","copyrightHolder":"A","author":[{}],"license":"l","licenseFile":"license.txt","section":""}`,
		"not found":       `{"modulePrefix":"x/","copyrightHolder":"A","author":[{}],"license":"l","licenseFile":"gone.txt"}`,
	} {
		write(doc)
		_, err := LoadProjectConfig(root)
		if f := AsFailure(err); err == nil || f.Code != 78 || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
