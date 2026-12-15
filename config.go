package workerkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const configName = "wk.json"

/** Config holds the settings of a workspace.
 *
 * Fields:
 *   ModulePrefix (string) — begins the module paths of the author's own Go
 *   modules; it ends in "/"
 *
 * Example:
 *   c := workerkit.Config{ModulePrefix: "github.com/me/"}
 */
type Config struct {
	ModulePrefix string
}

/** ProjectConfig holds the settings project create needs as well.
 *
 * Fields:
 *   CopyrightHolder (string) — who holds the copyright
 *   Author ([]json.RawMessage) — copied into codemeta.json as written, members
 *   in the order they were written
 *   License (string) — the license's URL
 *   LicenseText (string) — the content of the file licenseFile names
 *   Section (string) — the project list heading new entries go under; empty
 *   when not set
 *
 * Example:
 *   c, err := workerkit.LoadProjectConfig(w.Root)
 */
type ProjectConfig struct {
	Config
	CopyrightHolder string
	Author          []json.RawMessage
	License         string
	LicenseText     string
	Section         string
}

// jsonError is the first line of what encoding/json reports.
func jsonError(err error) string {
	first, _, _ := strings.Cut(err.Error(), "\n")
	return first
}

/** LoadConfig reads wk.json. Members it does not know are ignored.
 *
 * Parameters:
 *   root (string) — the workspace root
 *
 * Returns:
 *   Config — ModulePrefix ends in "/"
 *   error — a config Failure when the file or a needed member is missing or
 *   malformed
 *
 * Example:
 *   c, err := workerkit.LoadConfig(w.Root) // c.ModulePrefix == "github.com/me/"
 */
func LoadConfig(root string) (Config, error) {
	wanted := `it needs "modulePrefix", such as "github.com/NAME/"`
	text, err := os.ReadFile(filepath.Join(root, configName))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, BadConfig(fmt.Sprintf("no %s in %s; %s", configName, root, wanted))
	}
	if err != nil {
		return Config{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(text, &doc); err != nil {
		return Config{}, BadConfig(fmt.Sprintf("%s: %s", configName, jsonError(err)))
	}
	prefix, _ := doc["modulePrefix"].(string)
	if prefix == "" {
		return Config{}, BadConfig(fmt.Sprintf("%s: %s", configName, wanted))
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return Config{prefix}, nil
}

/** LoadProjectConfig reads wk.json and the license file it names.
 *
 * Parameters:
 *   root (string) — the workspace root
 *
 * Returns:
 *   ProjectConfig — the settings
 *   error — a config Failure naming the member that is missing, or the license
 *   file when it cannot be found
 *
 * Example:
 *   c, err := workerkit.LoadProjectConfig(w.Root) // c.CopyrightHolder
 */
func LoadProjectConfig(root string) (ProjectConfig, error) {
	base, err := LoadConfig(root)
	if err != nil {
		return ProjectConfig{}, err
	}
	raw, err := os.ReadFile(filepath.Join(root, configName))
	if err != nil {
		return ProjectConfig{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ProjectConfig{}, BadConfig(fmt.Sprintf("%s: %s", configName, jsonError(err)))
	}
	text := func(member string) (string, error) {
		v, _ := doc[member].(string)
		if v == "" {
			return "", BadConfig(fmt.Sprintf(`%s: it needs "%s"`, configName, member))
		}
		return v, nil
	}
	c := ProjectConfig{Config: base}
	if c.CopyrightHolder, err = text("copyrightHolder"); err != nil {
		return c, err
	}
	var authors struct {
		Author []json.RawMessage `json:"author"`
	}
	// An author that is not a list leaves the list empty, which is reported.
	_ = json.Unmarshal(raw, &authors)
	author := authors.Author
	if len(author) == 0 {
		return c, BadConfig(fmt.Sprintf(`%s: it needs "author", a list`, configName))
	}
	c.Author = author
	if c.License, err = text("license"); err != nil {
		return c, err
	}
	licenseFile, err := text("licenseFile")
	if err != nil {
		return c, err
	}
	body, err := os.ReadFile(filepath.Join(root, licenseFile))
	if errors.Is(err, fs.ErrNotExist) {
		return c, BadConfig(fmt.Sprintf("%s: licenseFile %s not found", configName, licenseFile))
	}
	if err != nil {
		return c, err
	}
	c.LicenseText = string(body)
	if _, set := doc["section"]; set {
		if c.Section, err = text("section"); err != nil {
			return c, err
		}
	}
	return c, nil
}
