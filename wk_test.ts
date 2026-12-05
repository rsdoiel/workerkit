// wk_test.ts runs the command line cases in testdata/cases.json against wk.
// The cases are data so that a later port can be checked with the same files.
// Set WK_BIN to test a built executable; otherwise wk.ts is run with Deno.
import { assertEquals, assertStringIncludes } from "@std/assert";
import { copy } from "@std/fs/copy";
import { walk } from "@std/fs/walk";
import { dirname, fromFileUrl, join, relative, resolve } from "@std/path";

type Case = {
  name: string;
  workspace: string;
  cwd: string;
  args: string[];
  exit: number;
  stdout?: string;
  json?: string;
  stdoutIncludes?: string[];
  stderrIncludes?: string[];
};

type Repo = {
  dir: string;
  steps: string[][];
  before?: Record<string, string>;
  after?: Record<string, string>;
};

const here = fromFileUrl(new URL(".", import.meta.url));
const data = join(here, "testdata");
const read = (path: string) => Deno.readTextFile(join(data, path));
const cases: Case[] = JSON.parse(await read("cases.json"));
const repos: Record<string, Repo[]> = JSON.parse(await read("git.json"));

const gitEnv = {
  GIT_CONFIG_GLOBAL: "/dev/null",
  GIT_CONFIG_NOSYSTEM: "1",
  GIT_AUTHOR_NAME: "t",
  GIT_AUTHOR_EMAIL: "t@example.org",
  GIT_COMMITTER_NAME: "t",
  GIT_COMMITTER_EMAIL: "t@example.org",
};

function command(args: string[]): [string, string[]] {
  const bin = Deno.env.get("WK_BIN");
  if (bin) return [resolve(here, bin), args];
  return [Deno.execPath(), [
    "run",
    "--config",
    join(here, "deno.json"),
    "--allow-read",
    "--allow-env",
    "--allow-run=git",
    join(here, "wk.ts"),
    ...args,
  ]];
}

async function write(dir: string, files: Record<string, string> = {}) {
  for (const [name, text] of Object.entries(files)) {
    const path = join(dir, name);
    await Deno.mkdir(dirname(path), { recursive: true });
    await Deno.writeTextFile(path, text);
  }
}

async function setUp(root: string, workspace: string) {
  await copy(join(data, workspace), root, { overwrite: true });
  for (const repo of repos[workspace] ?? []) {
    const dir = join(root, repo.dir);
    await Deno.mkdir(dir, { recursive: true });
    await write(dir, repo.before);
    for (const args of repo.steps) {
      const out = await new Deno.Command("git", {
        args,
        cwd: dir,
        env: gitEnv,
        stdout: "null",
        stderr: "piped",
      }).output();
      if (!out.success) throw new Error(new TextDecoder().decode(out.stderr));
    }
    await write(dir, repo.after);
  }
}

/** snapshot maps every file outside .git directories to its contents. */
async function snapshot(root: string): Promise<Record<string, string>> {
  const files: Record<string, string> = {};
  for await (
    const entry of walk(root, { includeDirs: false, skip: [/\/\.git\//] })
  ) {
    files[relative(root, entry.path)] = await Deno.readTextFile(entry.path);
  }
  return files;
}

for (const c of cases) {
  Deno.test(`wk: ${c.name}`, async () => {
    const root = await Deno.makeTempDir();
    try {
      await setUp(root, c.workspace);
      const before = await snapshot(root);
      const [program, args] = command(c.args);
      const out = await new Deno.Command(program, {
        args,
        cwd: join(root, c.cwd),
        env: gitEnv,
      }).output();
      const stdout = new TextDecoder().decode(out.stdout);
      const stderr = new TextDecoder().decode(out.stderr);
      assertEquals(out.code, c.exit, `exit code; stderr: ${stderr}`);
      if (c.stdout) {
        assertEquals(stdout, await read(join("expected", c.stdout)));
      }
      if (c.json) {
        assertEquals(
          JSON.parse(stdout),
          JSON.parse(await read(join("expected", c.json))),
        );
      }
      for (const s of c.stdoutIncludes ?? []) assertStringIncludes(stdout, s);
      for (const s of c.stderrIncludes ?? []) assertStringIncludes(stderr, s);
      assertEquals(await snapshot(root), before, "wk must not change files");
    } finally {
      await Deno.remove(root, { recursive: true });
    }
  });
}
