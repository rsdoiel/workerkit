package cli

import (
	"embed"
	"fmt"
	"io"

	"github.com/rsdoiel/workerkit"
)

// The bodies of the manual pages, one file for each topic. The pages wk-*.1.md
// in the repository are what wk help prints; make help-pages writes them.
//
//go:embed help/*.md
var helpFiles embed.FS

// topicFiles maps each help topic to the file holding its body and the name
// of its manual page. The empty topic is the main page.
var topicFiles = map[string][2]string{
	"":         {"main.md", "wk"},
	"index":    {"index.md", "wk-index"},
	"project":  {"project.md", "wk-project"},
	"repo":     {"repo.md", "wk-repo"},
	"deps":     {"deps.md", "wk-deps"},
	"release":  {"release.md", "wk-release"},
	"codemeta": {"codemeta.md", "wk-codemeta"},
	"handoff":  {"handoff.md", "wk-handoff"},
	"todo":     {"todo.md", "wk-todo"},
	"todofile": {"todofile.md", "wk-todofile"},
}

// topics holds the help pages by topic, with the page header added.
var topics = func() map[string]string {
	pages := map[string]string{}
	for topic, f := range topicFiles {
		body, err := helpFiles.ReadFile("help/" + f[0])
		if err != nil {
			panic(err)
		}
		pages[topic] = fmt.Sprintf("---\ntitle: %s\nsection: 1\nheader: user manual\nfooter: version %s %s\ndate: %s\nauthor: R. S. Doiel\n---\n\n%s",
			f[1], workerkit.Version, workerkit.ReleaseHash, workerkit.ReleaseDate, body)
	}
	return pages
}()

/** help prints a help topic.
 *
 * Parameters:
 *   stdout (io.Writer) — where the page goes
 *   topic (string) — a topic, or "" for the main page
 *
 * Returns:
 *   error — a usage Failure when there is no such topic
 *
 * Example:
 *   help(os.Stdout, "repo")
 */
func help(stdout io.Writer, topic string) error {
	text, ok := topics[topic]
	if !ok {
		return workerkit.Usage("no help topic " + topic)
	}
	fmt.Fprintln(stdout, text)
	return nil
}
