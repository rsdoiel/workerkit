// gomod_test.ts
import { assertEquals } from "@std/assert";
import {
  classify,
  goDirective,
  latestRelease,
  locateModule,
  parseGoMod,
} from "./gomod.ts";

Deno.test("parseGoMod: block and single-line requires, indirect, replace", () => {
  const m = parseGoMod(`module github.com/me/scripttool

go 1.27.4

require (
	github.com/me/fdx v1.0.6
	github.com/me/fountain v1.0.5 // indirect
)

require golang.org/x/text v0.20.0

replace github.com/me/osf => ../osf

replace (
	github.com/me/termlib v0.0.10 => ../termlib
)
`);
  assertEquals(m.module, "github.com/me/scripttool");
  assertEquals(m.requires, [
    { path: "github.com/me/fdx", version: "v1.0.6", indirect: false },
    { path: "github.com/me/fountain", version: "v1.0.5", indirect: true },
    { path: "golang.org/x/text", version: "v0.20.0", indirect: false },
  ]);
  assertEquals(m.replaced, [
    "github.com/me/osf",
    "github.com/me/termlib",
  ]);
});

Deno.test("locateModule: plain, nested and major-version module paths", () => {
  assertEquals(locateModule("github.com/me/fdx"), {
    repo: "github.com/me/fdx",
    tagPrefix: "",
    major: 0,
  });
  assertEquals(locateModule("github.com/me/knowledge/semantic"), {
    repo: "github.com/me/knowledge",
    tagPrefix: "semantic/",
    major: 0,
  });
  assertEquals(locateModule("github.com/me/foo/sub/v2"), {
    repo: "github.com/me/foo",
    tagPrefix: "sub/",
    major: 2,
  });
});

Deno.test("latestRelease: highest release, numeric order, pre-releases and other modules skipped", () => {
  const root = locateModule("github.com/me/knowledge");
  const tags = [
    "v0.0.9",
    "v0.0.33",
    "v0.0.10",
    "v0.0.34-rc1",
    "semantic/v0.0.40",
    "notes",
    "v2.0.0",
  ];
  assertEquals(latestRelease(tags, root), "v0.0.33");
  assertEquals(
    latestRelease(tags, locateModule("github.com/me/knowledge/semantic")),
    "v0.0.40",
  );
  assertEquals(
    latestRelease(tags, locateModule("github.com/me/knowledge/v2")),
    "v2.0.0",
  );
  assertEquals(latestRelease(["notes"], root), undefined);
});

Deno.test("classify: current, stale, ahead by pseudo-version, unreleased", () => {
  assertEquals(classify("v0.0.11", "v0.0.11"), "current");
  assertEquals(classify("v0.0.10", "v0.0.11"), "stale");
  assertEquals(classify("v0.0.9", "v0.0.10"), "stale");
  assertEquals(
    classify("v0.0.12-0.20261201120000-abcdef123456", "v0.0.11"),
    "ahead",
  );
  // A pseudo-version based on the release before is still older than it.
  assertEquals(
    classify("v0.0.11-0.20261101120000-abcdef123456", "v0.0.11"),
    "stale",
  );
  assertEquals(
    classify("v0.0.0-20261201120000-abcdef123456", undefined),
    "unreleased",
  );
});

Deno.test("goDirective: reads the go line, not toolchain or godebug", () => {
  assertEquals(
    goDirective("module a\ngodebug x=1\ngo 1.27.4 // c\ntoolchain go1.28.0\n"),
    "1.27.4",
  );
  assertEquals(goDirective("module a\n"), undefined);
});
