// write_test.ts runs wk under a file size limit, so that it dies partway
// through a write, and checks that no file is left cut short. It also checks
// what replacing a file must not change. Set WK_BIN to test a built program.
import { assert, assertEquals } from "@std/assert";
import { dirname, fromFileUrl, join, resolve } from "@std/path";

const here = fromFileUrl(new URL(".", import.meta.url));
/** Larger than the limit, whether the shell counts it in 512 or 1024 bytes. */
const big = "x".repeat(8 * 1024 * 1024);
const limit = 4096;

type Workspace = {
  root: string;
  put: (path: string, text: string) => Promise<void>;
  read: (path: string) => Promise<string>;
  /** Runs wk, under the file size limit when limited. */
  wk: (args: string[], limited?: boolean) => Promise<number>;
};

async function workspace(then: (w: Workspace) => Promise<void>) {
  const root = await Deno.realPath(await Deno.makeTempDir());
  const bin = await Deno.makeTempDir();
  try {
    for (const tool of ["cmt", "go", "kb"]) {
      await Deno.symlink(
        join(here, "testdata", "tools", tool),
        join(bin, tool),
      );
    }
    const put = async (path: string, text: string) => {
      await Deno.mkdir(dirname(join(root, path)), { recursive: true });
      await Deno.writeTextFile(join(root, path), text);
    };
    const built = Deno.env.get("WK_BIN");
    const program = built ? [resolve(here, built)] : [
      Deno.execPath(),
      "run",
      "--config",
      join(here, "deno.json"),
      "--allow-read",
      "--allow-write",
      "--allow-env",
      "--allow-run=git,go,cmt,kb",
      join(here, "wk.ts"),
    ];
    const wk = async (args: string[], limited = false) => {
      const script = limited ? `ulimit -f ${limit}; exec "$@"` : 'exec "$@"';
      const out = await new Deno.Command("/bin/sh", {
        args: ["-c", script, "sh", ...program, ...args],
        cwd: root,
        env: {
          PATH: `${bin}:${Deno.env.get("PATH")}`,
          WK_CALLS: join(bin, "calls"),
          GIT_CONFIG_GLOBAL: "/dev/null",
          GIT_CONFIG_NOSYSTEM: "1",
          USER: "t",
        },
        stdout: "null",
        stderr: "null",
      }).output();
      return out.code;
    };
    await put("Experiments.md", "# Experiments\n\n## Tools\n");
    await put("license.txt", "LICENSE TEXT\n");
    await put(
      "wk.json",
      JSON.stringify({
        modulePrefix: "example.com/me/",
        copyrightHolder: "A. Author",
        author: [{ type: "Person", givenName: "A.", familyName: "Author" }],
        license: "https://example.org/license.txt",
        licenseFile: "license.txt",
        section: "Tools",
      }),
    );
    const read = (path: string) => Deno.readTextFile(join(root, path));
    await then({ root, put, read, wk });
  } finally {
    await Deno.remove(root, { recursive: true });
    await Deno.remove(bin, { recursive: true });
  }
}

const create = [
  "project",
  "create",
  "frob",
  "go",
  "module",
  "--description",
  "Frobs.",
];

async function there(path: string): Promise<boolean> {
  return await Deno.lstat(path).then(() => true, () => false);
}

/** unchanged runs wk under the limit and checks that a file too large to be
 * rewritten within it is as it was. */
async function unchanged(w: Workspace, args: string[], path: string) {
  const before = await w.read(path);
  assert(await w.wk(args, true) !== 0, "wk should have failed");
  const after = await w.read(path);
  assertEquals(after.length, before.length, `length of ${path}`);
  assert(after === before, `${path} changed`);
}

Deno.test("a new file cut short is not left, and a rerun writes it", async () => {
  await workspace(async (w) => {
    await w.put("license.txt", big);
    assert(await w.wk(create, true) !== 0, "wk should have failed");
    assert(!await there(join(w.root, "frob/LICENSE")), "frob/LICENSE is there");
    assertEquals(await w.wk(create), 0);
    assert(await w.read("frob/LICENSE") === big, "frob/LICENSE is not whole");
  });
});

Deno.test("the project list survives a write cut short", async () => {
  await workspace(async (w) => {
    await w.put("Experiments.md", `# Experiments\n\n${big}\n\n## Tools\n`);
    await unchanged(w, create, "Experiments.md");
  });
});

Deno.test("the records index survives a write cut short", async () => {
  await workspace(async (w) => {
    await w.put("agents/projects/index.md", `# Index\n\n${big}\n`);
    await unchanged(w, create, "agents/projects/index.md");
  });
});

/** nested makes the workspace a repository holding another. */
async function nested(w: Workspace) {
  for (const dir of [".", "inner"]) {
    await Deno.mkdir(join(w.root, dir), { recursive: true });
    const out = await new Deno.Command("git", {
      args: ["init", "-q"],
      cwd: join(w.root, dir),
    }).output();
    assert(out.success, "git init");
  }
}

Deno.test(".gitignore survives a write cut short", async () => {
  await workspace(async (w) => {
    await nested(w);
    await w.put(".gitignore", `# ${big}\n`);
    await unchanged(w, ["repo", "ignore", "--write"], ".gitignore");
  });
});

Deno.test("codemeta.json survives a write cut short", async () => {
  await workspace(async (w) => {
    await w.put("Experiments.md", "# Experiments\n\n## Tools\n\nfrob\n: F.\n");
    await w.put("frob/go.mod", "module example.com/me/frob\n\ngo 1.24\n");
    await w.put(
      "frob/codemeta.json",
      JSON.stringify({
        name: "frob",
        description: big,
        programmingLanguage: ["Go >= 1.20"],
        softwareRequirements: ["Go >= 1.20"],
      }),
    );
    await unchanged(w, ["codemeta", "sync", "--write"], "frob/codemeta.json");
  });
});

Deno.test("a hand-off cut short is not left", async () => {
  await workspace(async (w) => {
    const dir = "agents/hand-off";
    await w.put(`${dir}/old.md`, `---\n---\n\n## State Recap\n\n${big}\n`);
    await Deno.symlink("hand-off/old.md", join(w.root, "agents/STATE.md"));
    const args = ["handoff", "new", "next", "workspace"];
    assert(await w.wk(args, true) !== 0, "wk should have failed");
    const left: string[] = [];
    for await (const e of Deno.readDir(join(w.root, dir))) {
      if (e.name.endsWith(".md")) left.push(e.name);
    }
    assertEquals(left, ["old.md"]);
  });
});

Deno.test("a replaced file keeps its link and its mode", async () => {
  await workspace(async (w) => {
    await nested(w);
    await w.put("settings/ignore", "# kept\n");
    await Deno.chmod(join(w.root, "settings/ignore"), 0o600);
    await Deno.symlink("settings/ignore", join(w.root, ".gitignore"));
    assertEquals(await w.wk(["repo", "ignore", "--write"]), 0);
    assertEquals(
      await Deno.readLink(join(w.root, ".gitignore")),
      "settings/ignore",
    );
    assert((await w.read("settings/ignore")).includes("/inner\n"));
    const mode = (await Deno.stat(join(w.root, "settings/ignore"))).mode!;
    assertEquals(mode & 0o777, 0o600);
  });
});

Deno.test("a read-only file is not replaced", async () => {
  await workspace(async (w) => {
    await nested(w);
    await w.put(".gitignore", "# kept\n");
    await Deno.chmod(join(w.root, ".gitignore"), 0o400);
    assertEquals(await w.wk(["repo", "ignore", "--write"]), 77);
    assertEquals(await w.read(".gitignore"), "# kept\n");
  });
});
