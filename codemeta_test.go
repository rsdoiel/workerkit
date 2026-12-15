package workerkit

import (
	"encoding/json"
	"reflect"
	"testing"
)

const goModText = `module github.com/me/demo

go 1.27.4

require (
	github.com/me/fountain v1.0.5
	github.com/me/knowledge v0.0.33
	github.com/me/opml v0.0.12 // indirect
	github.com/me/termlib v0.0.12 // indirect
	gopkg.in/yaml.v3 v3.0.1
)
`

const metaPrefix = "github.com/me/"

// metaOf reads a codemeta.json object the way SyncCodemeta is given it.
func metaOf(t *testing.T, text string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func syncOf(t *testing.T, meta string, mod ...string) SyncResult {
	t.Helper()
	text := goModText
	if len(mod) > 0 {
		text = mod[0]
	}
	r, err := SyncCodemeta(metaOf(t, meta), text, metaPrefix)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// decoded reads an update back as plain JSON values.
func decoded(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return v
}

func TestSyncUpdatesAddsDirectButNeverAddsIndirect(t *testing.T) {
	r := syncOf(t, `{
	  "programmingLanguage": ["Go >= 1.27.3"],
	  "softwareRequirements": [
	    "Go >= 1.27.3",
	    "github.com/me/fountain >= 1.0.3",
	    "github.com/me/opml >= 0.0.11",
	    "gopkg.in/yaml.v3 >= 3.0.0"
	  ]}`)
	want := []any{
		"Go >= 1.27.4",
		"github.com/me/fountain >= 1.0.5",
		"github.com/me/opml >= 0.0.12",
		"github.com/me/knowledge >= 0.0.33",
		"gopkg.in/yaml.v3 >= 3.0.0",
	}
	if got := decoded(t, r.Updates["softwareRequirements"]); !reflect.DeepEqual(got, want) {
		t.Errorf("softwareRequirements = %v", got)
	}
	if got := decoded(t, r.Updates["programmingLanguage"]); !reflect.DeepEqual(got, []any{"Go >= 1.27.4"}) {
		t.Errorf("programmingLanguage = %v", got)
	}
	var seen [][3]string
	for _, c := range r.Changes {
		seen = append(seen, [3]string{c.Field, c.Kind, c.Name})
	}
	wantChanges := [][3]string{
		{"softwareRequirements", "update", "Go"},
		{"softwareRequirements", "update", "github.com/me/fountain"},
		{"softwareRequirements", "update", "github.com/me/opml"},
		{"softwareRequirements", "add", "github.com/me/knowledge"},
		{"programmingLanguage", "update", "Go"},
	}
	if !reflect.DeepEqual(seen, wantChanges) {
		t.Errorf("changes = %v", seen)
	}
}

func TestSyncKeepsHandWordedEntries(t *testing.T) {
	r := syncOf(t, `{"softwareRequirements": [
	  "Go >= 1.27.4",
	  "Ollama plus Ollama models",
	  "kb (github.com/me/knowledge) >= 0.0.30",
	  "github.com/me/fountain >= 1.0.5 (screenplays)"]}`)
	want := []any{
		"Go >= 1.27.4",
		"Ollama plus Ollama models",
		"kb (github.com/me/knowledge) >= 0.0.33",
		"github.com/me/fountain >= 1.0.5 (screenplays)",
	}
	if got := decoded(t, r.Updates["softwareRequirements"]); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if len(r.Changes) != 1 {
		t.Errorf("changes = %+v", r.Changes)
	}
}

func TestSyncBareAndNestedModules(t *testing.T) {
	r := syncOf(t, `{"softwareRequirements": ["github.com/me/knowledge/semantic >= 0.0.1", "github.com/me/knowledge"]}`,
		"module github.com/me/demo\nrequire github.com/me/knowledge v0.0.33\n")
	want := []any{"github.com/me/knowledge/semantic >= 0.0.1", "github.com/me/knowledge >= 0.0.33"}
	if got := decoded(t, r.Updates["softwareRequirements"]); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if len(r.Changes) != 1 || r.Changes[0].Kind != "update" {
		t.Errorf("changes = %+v", r.Changes)
	}
	if len(r.Warnings) != 1 { // semantic is listed but not required
		t.Errorf("warnings = %v", r.Warnings)
	}
}

func TestSyncInStepChangesNothing(t *testing.T) {
	r := syncOf(t, `{"programmingLanguage": "Go", "softwareRequirements": [
	  "Go >= 1.27.4", {"type": "SoftwareSourceCode", "name": "x"},
	  "github.com/me/fountain >= 1.0.5", "github.com/me/knowledge >= 0.0.33"]}`)
	if len(r.Changes) != 0 || len(r.Updates) != 0 {
		t.Errorf("got %+v", r)
	}
}

func TestSyncCreatesAMissingListAndSkipsReplaced(t *testing.T) {
	r := syncOf(t, `{}`, "module github.com/me/demo\ngo 1.27.4\nrequire (\n github.com/me/osf v0.0.0\n github.com/me/fdx v1.0.6\n)\nreplace github.com/me/osf => ../osf\n")
	want := []any{"Go >= 1.27.4", "github.com/me/fdx >= 1.0.6"}
	if got := decoded(t, r.Updates["softwareRequirements"]); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if len(r.Warnings) != 1 {
		t.Errorf("warnings = %v", r.Warnings)
	}
	// A null list is an empty one.
	if r := syncOf(t, `{"softwareRequirements": null}`); len(r.Changes) == 0 {
		t.Error("null list should be filled")
	}
}

func TestSyncRefusesAListThatIsNotAList(t *testing.T) {
	_, err := SyncCodemeta(metaOf(t, `{"softwareRequirements": "Go"}`), goModText, metaPrefix)
	if err == nil || err.Error() != "softwareRequirements is not a list" {
		t.Errorf("err = %v", err)
	}
}

// A name is only matched whole: fountainx is not fountain, and a path in
// parentheses names a module only when it is that module.
func TestSyncMatchesNamesWhole(t *testing.T) {
	r := syncOf(t, `{"softwareRequirements": ["Go >= 1.27.4", "github.com/me/fountainx >= 9.0.0", "github.com/me/knowledge >= 0.0.33"]}`)
	for _, c := range r.Changes {
		if c.Name == "github.com/me/fountainx" || c.Kind == "update" {
			t.Errorf("unexpected %+v", c)
		}
	}
	// fountain is added, after the author's last entry.
	got := decoded(t, r.Updates["softwareRequirements"]).([]any)
	if got[len(got)-1] != "github.com/me/fountain >= 1.0.5" {
		t.Errorf("got %v", got)
	}
}

// Objects in the list keep their members in the order they were written.
func TestSyncKeepsOtherItemsAsWritten(t *testing.T) {
	r := syncOf(t, `{"softwareRequirements": ["Go >= 1.20", {"zeta": 1, "alpha": {"b": 2, "a": 1}}]}`)
	got, err := ReplaceMember("{\n  \"softwareRequirements\": []\n}\n", "softwareRequirements", r.Updates["softwareRequirements"])
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"softwareRequirements\": [\n    \"Go >= 1.27.4\",\n    \"github.com/me/fountain >= 1.0.5\",\n    \"github.com/me/knowledge >= 0.0.33\",\n    {\n      \"zeta\": 1,\n      \"alpha\": {\n        \"b\": 2,\n        \"a\": 1\n      }\n    }\n  ]\n}\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReplaceMemberChangesOnlyThatTopLevelMember(t *testing.T) {
	text := "{\n  \"x\": {\"softwareRequirements\": []},\n  \"description\": \"a \\u00e9 [ \\\" }\",\n  \"softwareRequirements\": [\n    \"a\"\n  ],\n  \"version\": \"1\"\n}"
	got, err := ReplaceMember(text, "softwareRequirements", []string{"b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"x\": {\"softwareRequirements\": []},\n  \"description\": \"a \\u00e9 [ \\\" }\",\n  \"softwareRequirements\": [\n    \"b\",\n    \"c\"\n  ],\n  \"version\": \"1\"\n}"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReplaceMemberAppendsAMissingMember(t *testing.T) {
	got, _ := ReplaceMember("{\n  \"name\": \"x\"\n}\n", "softwareRequirements", []string{"a"})
	want := "{\n  \"name\": \"x\",\n  \"softwareRequirements\": [\n    \"a\"\n  ]\n}\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got, _ = ReplaceMember("{}\n", "k", 1)
	if want := "{\n  \"k\": 1\n}\n"; got != want {
		t.Errorf("empty object: got %q, want %q", got, want)
	}
}

func TestReplaceMemberKeepsLineEndingsAndLastOfRepeatedMembers(t *testing.T) {
	got, _ := ReplaceMember("{\r\n  \"a\": 1\r\n}\r\n", "a", []int{1, 2})
	if want := "{\r\n  \"a\": [\r\n    1,\r\n    2\r\n  ]\r\n}\r\n"; got != want {
		t.Errorf("CRLF: got %q, want %q", got, want)
	}
	got, _ = ReplaceMember(`{"a": 1, "a": 2}`, "a", 3)
	if want := `{"a": 1, "a": 3}`; got != want {
		t.Errorf("repeated: got %q, want %q", got, want)
	}
}
