package workerkit

import (
	"embed"
	"regexp"
)

// templateFiles are the files project create writes from, one for each kind
// of file; they are the templates/ directory of the repository.
//
//go:embed templates/*.tmpl
var templateFiles embed.FS

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// fillTemplate replaces each {key} that has a value; a {key} without one, and
// braces around anything but a word, are left as written. A value is never
// itself filled in.
func fillTemplate(text string, values map[string]string) string {
	return placeholder.ReplaceAllStringFunc(text, func(all string) string {
		if v, ok := values[all[1:len(all)-1]]; ok {
			return v
		}
		return all
	})
}

// readTemplate reads a template by the name of the file it makes: "README.md"
// is templates/README.md.tmpl.
func readTemplate(name string) (string, error) {
	b, err := templateFiles.ReadFile("templates/" + name + ".tmpl")
	return string(b), err
}

// template reads a template and fills in its placeholders.
func template(name string, values map[string]string) (string, error) {
	text, err := readTemplate(name)
	if err != nil {
		return "", err
	}
	return fillTemplate(text, values), nil
}
