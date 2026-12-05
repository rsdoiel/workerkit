// create_test.ts builds and tests a project made by wk with the real go and
// cmt, so that a template cannot rot unnoticed. kb is a stand-in.
import { assertEquals, assertStringIncludes } from "@std/assert";
import { fromFileUrl, join, resolve } from "@std/path";

const here = fromFileUrl(new URL(".", import.meta.url));

async function run(
  program: string,
  args: string[],
  cwd: string,
  env: Record<string, string> = {},
) {
  const out = await new Deno.Command(program, { args, cwd, env }).output();
  const decode = (b: Uint8Array) => new TextDecoder().decode(b);
  assertEquals(
    out.code,
    0,
    `${program} ${args.join(" ")}: ${decode(out.stderr)}${decode(out.stdout)}`,
  );
  return decode(out.stdout);
}

/** created makes a project with wk and the real tools, then hands over. */
async function created(
  kind: string,
  then: (project: string, go: Record<string, string>) => Promise<void>,
) {
  const root = await Deno.makeTempDir();
  const bin = await Deno.makeTempDir();
  try {
    await Deno.symlink(
      join(here, "testdata", "tools", "kb"),
      join(bin, "kb"),
    );
    await Deno.writeTextFile(
      join(root, "Experiments.md"),
      "# Experiments\n\n## Tools\n",
    );
    await Deno.writeTextFile(join(root, "license.txt"), "LICENSE TEXT\n");
    await Deno.writeTextFile(
      join(root, "wk.json"),
      JSON.stringify({
        modulePrefix: "example.com/me/",
        copyrightHolder: "A. Author",
        author: [{ type: "Person", givenName: "A.", familyName: "Author" }],
        license: "https://example.org/license.txt",
        licenseFile: "license.txt",
        section: "Tools",
      }),
    );
    const wk = Deno.env.get("WK_BIN");
    const [program, first] = wk ? [resolve(here, wk), []] : [Deno.execPath(), [
      "run",
      "--config",
      join(here, "deno.json"),
      "--allow-read",
      "--allow-write",
      "--allow-env",
      "--allow-run=git,go,cmt,kb",
      join(here, "wk.ts"),
    ]];
    await run(
      program,
      [
        ...first,
        "project",
        "create",
        "frob",
        "go",
        kind,
        "--description",
        'Frobs "things" {fast}.',
      ],
      root,
      {
        PATH: `${bin}:${Deno.env.get("PATH")}`,
        WK_CALLS: join(bin, "calls"),
      },
    );
    const project = join(root, "frob");
    const go = { GOTOOLCHAIN: "local", GOFLAGS: "-mod=mod", GOWORK: "off" };
    await then(project, go);
  } finally {
    await Deno.remove(root, { recursive: true });
    await Deno.remove(bin, { recursive: true });
  }
}

/** checked vets, tests and format-checks a created project. */
async function checked(
  project: string,
  go: Record<string, string>,
  files: string[],
) {
  await run("go", ["vet", "./..."], project, go);
  await run("go", ["test", "./..."], project, go);
  // version.go is written by cmt, which does not format it.
  assertEquals(await run("gofmt", ["-l", ...files], project), "");
}

Deno.test("a created Go module vets, tests and is formatted", async () => {
  await created("module", async (project, go) => {
    await checked(project, go, ["frob.go", "frob_test.go"]);
  });
});

Deno.test("a created Go program builds, runs and passes its tests", async () => {
  await created("cli", async (project, go) => {
    await checked(project, go, ["frob.go", "frob_test.go", "cmd", "internal"]);
    await run("go", ["build", "-o", "bin/frob", "./cmd/frob"], project, go);
    const frob = join(project, "bin", "frob");
    assertStringIncludes(await run(frob, ["--version"], project), "frob 0.0.0");
    assertStringIncludes(
      await run(frob, ["--help"], project),
      'Frobs "things" {fast}.',
    );
    assertStringIncludes(await run(frob, ["-l"], project), "LICENSE TEXT");
    const bad = await new Deno.Command(frob, { args: ["--bogus"] }).output();
    assertEquals(bad.code, 2);
    assertEquals(
      new TextDecoder().decode(bad.stderr),
      "frob: unknown option --bogus\n",
    );
  });
});
