// codemeta_test.ts
import { assertEquals } from "@std/assert";
import { replaceMember, syncCodemeta } from "./codemeta.ts";

const goMod = `module github.com/me/demo

go 1.27.4

require (
	github.com/me/fountain v1.0.5
	github.com/me/knowledge v0.0.33
	github.com/me/opml v0.0.12 // indirect
	github.com/me/termlib v0.0.12 // indirect
	gopkg.in/yaml.v3 v3.0.1
)
`;

const prefix = "github.com/me/";

function sync(meta: Record<string, unknown>, mod = goMod) {
  return syncCodemeta(meta, mod, prefix);
}

Deno.test("syncCodemeta: updates, adds direct, updates but never adds indirect", () => {
  const r = sync({
    programmingLanguage: ["Go >= 1.27.3"],
    softwareRequirements: [
      "Go >= 1.27.3",
      "github.com/me/fountain >= 1.0.3",
      "github.com/me/opml >= 0.0.11",
      "gopkg.in/yaml.v3 >= 3.0.0",
    ],
  });
  assertEquals(r.updates.softwareRequirements, [
    "Go >= 1.27.4",
    "github.com/me/fountain >= 1.0.5",
    "github.com/me/opml >= 0.0.12",
    "github.com/me/knowledge >= 0.0.33",
    "gopkg.in/yaml.v3 >= 3.0.0",
  ]);
  assertEquals(r.updates.programmingLanguage, ["Go >= 1.27.4"]);
  assertEquals(r.changes.map((c) => [c.field, c.kind, c.name]), [
    ["softwareRequirements", "update", "Go"],
    ["softwareRequirements", "update", "github.com/me/fountain"],
    ["softwareRequirements", "update", "github.com/me/opml"],
    ["softwareRequirements", "add", "github.com/me/knowledge"],
    ["programmingLanguage", "update", "Go"],
  ]);
});

Deno.test("syncCodemeta: a hand-worded entry keeps its wording and gets the version", () => {
  const r = sync({
    softwareRequirements: [
      "Go >= 1.27.4",
      "Ollama plus Ollama models",
      "kb (github.com/me/knowledge) >= 0.0.30",
      "github.com/me/fountain >= 1.0.5 (screenplays)",
    ],
  });
  assertEquals(r.updates.softwareRequirements, [
    "Go >= 1.27.4",
    "Ollama plus Ollama models",
    "kb (github.com/me/knowledge) >= 0.0.33",
    "github.com/me/fountain >= 1.0.5 (screenplays)",
  ]);
  assertEquals(r.changes.length, 1);
});

Deno.test("syncCodemeta: a bare module entry gets a version; a nested module is its own", () => {
  const r = sync(
    {
      softwareRequirements: [
        "github.com/me/knowledge/semantic >= 0.0.1",
        "github.com/me/knowledge",
      ],
    },
    "module github.com/me/demo\nrequire github.com/me/knowledge v0.0.33\n",
  );
  assertEquals(r.updates.softwareRequirements, [
    "github.com/me/knowledge/semantic >= 0.0.1",
    "github.com/me/knowledge >= 0.0.33",
  ]);
  assertEquals(r.changes.map((c) => c.kind), ["update"]);
  assertEquals(r.warnings.length, 1); // semantic is listed but not required
});

Deno.test("syncCodemeta: in step means no updates; other values are untouched", () => {
  const r = sync({
    programmingLanguage: "Go",
    softwareRequirements: [
      "Go >= 1.27.4",
      { type: "SoftwareSourceCode", name: "x" },
      "github.com/me/fountain >= 1.0.5",
      "github.com/me/knowledge >= 0.0.33",
    ],
  });
  assertEquals(r.changes, []);
  assertEquals(r.updates, {});
});

Deno.test("syncCodemeta: missing list is created; replaced modules are skipped with a warning", () => {
  const r = sync(
    {},
    "module github.com/me/demo\ngo 1.27.4\nrequire (\n github.com/me/osf v0.0.0\n github.com/me/fdx v1.0.6\n)\nreplace github.com/me/osf => ../osf\n",
  );
  assertEquals(r.updates.softwareRequirements, [
    "Go >= 1.27.4",
    "github.com/me/fdx >= 1.0.6",
  ]);
  assertEquals(r.warnings.length, 1);
});

Deno.test("replaceMember: changes only that top-level member", () => {
  const text =
    '{\n  "x": {"softwareRequirements": []},\n  "description": "a \\u00e9 [ \\" }",\n  "softwareRequirements": [\n    "a"\n  ],\n  "version": "1"\n}';
  assertEquals(
    replaceMember(text, "softwareRequirements", ["b", "c"]),
    text.replace('[\n    "a"\n  ]', '[\n    "b",\n    "c"\n  ]'),
  );
});

Deno.test("replaceMember: appends a missing member", () => {
  assertEquals(
    replaceMember('{\n  "name": "x"\n}\n', "softwareRequirements", ["a"]),
    '{\n  "name": "x",\n  "softwareRequirements": [\n    "a"\n  ]\n}\n',
  );
});
