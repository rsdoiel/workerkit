// wk_test.ts runs the command line cases in testdata/cases.json against wk.
// The cases are data so that a later port can be checked with the same files.
// Set WK_BIN to test a built executable; otherwise wk.ts is run with Deno.
import { assertEquals, assertRejects, assertStringIncludes } from "@std/assert";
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
  /** Files the command creates or rewrites, with their new contents. */
  changed?: Record<string, string>;
  /** Paths that must not exist afterwards. */
  absent?: string[];
  /** The origin URL expected in each named repository. */
  origins?: Record<string, string>;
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

/** gitHosts sends the URLs of the hosting services to bare repositories
 * under .remotes in the test workspace. Only local transport is allowed, so a
 * test can never reach the network. */
function gitHosts(root: string): Record<string, string> {
  const hosts = ["git@github.com:", "git@codeberg.org:", "https://github.com/"];
  const env: Record<string, string> = {
    GIT_ALLOW_PROTOCOL: "file",
    GIT_SSH_COMMAND: "false",
    GIT_CONFIG_COUNT: String(hosts.length),
  };
  hosts.forEach((host, i) => {
    env[`GIT_CONFIG_KEY_${i}`] = `url.${join(root, ".remotes")}/.insteadOf`;
    env[`GIT_CONFIG_VALUE_${i}`] = host;
  });
  return env;
}

function command(args: string[]): [string, string[]] {
  const bin = Deno.env.get("WK_BIN");
  if (bin) return [resolve(here, bin), args];
  return [Deno.execPath(), [
    "run",
    "--config",
    join(here, "deno.json"),
    "--allow-read",
    "--allow-write",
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
        env: { ...gitEnv, ...gitHosts(root) },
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
      assertEquals(
        await snapshot(root),
        { ...before, ...c.changed },
        "files after wk",
      );
      for (const path of c.absent ?? []) {
        await assertRejects(() => Deno.lstat(join(root, path)));
      }
      for (const [dir, url] of Object.entries(c.origins ?? {})) {
        const origin = await new Deno.Command("git", {
          args: ["config", "--local", "remote.origin.url"],
          cwd: join(root, dir),
          env: gitEnv,
        }).output();
        assertEquals(new TextDecoder().decode(origin.stdout).trim(), url);
      }
    } finally {
      await Deno.remove(root, { recursive: true });
    }
  });
}
