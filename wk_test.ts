// wk_test.ts runs the command line cases in testdata/cases.json against wk.
// The cases are data so that a later port can be checked with the same files.
// Set WK_BIN to test a built executable; otherwise wk.ts is run with Deno.
import {
  assert,
  assertEquals,
  assertRejects,
  assertStringIncludes,
} from "@std/assert";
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
  stderrExcludes?: string[];
  /** Files written (or, when null, removed) in a repository of the workspace,
   * then committed and pushed, before the command; "{today}" is filled in. */
  commit?: Record<string, string | null>;
  /** Git commands run before the command, each a directory and arguments. */
  git?: string[][];
  /** The first column of each line of standard output, in order. */
  failing?: string[];
  /** Files the command creates or rewrites, with their new contents. */
  changed?: Record<string, string>;
  /** Files and symbolic links added to the workspace before the command, and
   * extra environment; "{today}" is filled in, in paths too. */
  setup?: Record<string, string>;
  setupLinks?: Record<string, string>;
  env?: Record<string, string>;
  /** Symbolic links the command creates or repoints, with their targets. */
  links?: Record<string, string>;
  /** Paths that must not exist afterwards. */
  absent?: string[];
  /** A run of the same command before the one checked, expected to fail, and
   * what is then removed from and written to the workspace. Files written here
   * must survive the checked run. */
  first?: {
    exit: number;
    stdout: string;
    stderrIncludes: string[];
    remove: string[];
    write?: Record<string, string>;
  };
  /** The origin URL expected in each named repository. */
  origins?: Record<string, string>;
  /** The programs on PATH, git being the real one and the others stand-ins
   * from testdata/tools; without this the real PATH is used. */
  tools?: string[];
  /** A directory under expected/ whose files the command creates or rewrites;
   * "_gitignore" stands for ".gitignore". */
  created?: string;
  /** What the stand-ins are expected to log, one "directory: command" each. */
  calls?: string[];
  /** The branch expected to be checked out in each named repository. */
  branches?: Record<string, string>;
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
/** The symbolic links of each workspace, by path, with their targets. */
const linked: Record<string, Record<string, string>> = JSON.parse(
  await read("links.json"),
);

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
    // As the program is built.
    "--quiet",
    "--config",
    join(here, "deno.json"),
    "--allow-read",
    "--allow-write",
    "--allow-env",
    "--allow-run=git,go,cmt,kb",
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
  await link(root, linked[workspace]);
  for (const repo of repos[workspace] ?? []) {
    const dir = join(root, repo.dir);
    await Deno.mkdir(dir, { recursive: true });
    await write(dir, filled(repo.before));
    for (const args of repo.steps) await git(dir, args);
    await write(dir, filled(repo.after));
  }
}

/** git runs one setup step. */
async function git(dir: string, args: string[]) {
  const out = await new Deno.Command("git", {
    args,
    cwd: dir,
    env: gitEnv,
    stdout: "null",
    stderr: "piped",
  }).output();
  if (!out.success) throw new Error(new TextDecoder().decode(out.stderr));
}

/** commit changes files in the workspace's repositories, then commits and
 * pushes each repository touched. The first part of a path is the repository. */
async function commit(root: string, files: Record<string, string | null> = {}) {
  for (const [name, text] of Object.entries(files)) {
    if (text === null) await Deno.remove(join(root, name));
    else await write(root, filled({ [name]: text }));
  }
  for (const repo of new Set(Object.keys(files).map((f) => f.split("/")[0]))) {
    const dir = join(root, repo);
    await git(dir, ["add", "-A"]);
    await git(dir, ["commit", "-q", "-m", "case"]);
    await git(dir, ["push", "-q", "origin", "main"]);
  }
}

/** link makes symbolic links below a directory. */
async function link(dir: string, links: Record<string, string> = {}) {
  for (const [name, target] of Object.entries(links)) {
    const path = join(dir, name);
    await Deno.mkdir(dirname(path), { recursive: true });
    await Deno.symlink(target, path);
  }
}

/** linksIn maps every symbolic link outside .git directories to its target. */
async function linksIn(root: string): Promise<Record<string, string>> {
  const links: Record<string, string> = {};
  for await (const e of walk(root, { skip: [/\/\.git\//] })) {
    if (e.isSymlink) {
      links[relative(root, e.path)] = await Deno.readLink(e.path);
    }
  }
  return links;
}

/** snapshot maps every file outside .git directories to its contents. */
async function snapshot(root: string): Promise<Record<string, string>> {
  const files: Record<string, string> = {};
  for await (
    const entry of walk(root, {
      includeDirs: false,
      includeSymlinks: false,
      skip: [/\/\.git\//],
    })
  ) {
    files[relative(root, entry.path)] = await Deno.readTextFile(entry.path);
  }
  return files;
}

/** fill replaces the values in expected files that depend on the day. */
function fill(text: string): string {
  const now = new Date();
  const two = (n: number) => String(n).padStart(2, "0");
  const today = `${now.getFullYear()}-${two(now.getMonth() + 1)}-${
    two(now.getDate())
  }`;
  return text.replaceAll("{today}", today)
    .replaceAll("{ymd}", today.replaceAll("-", ""))
    .replaceAll("{year}", String(now.getFullYear()));
}

/** filled fills in the keys and values of a map of paths. */
function filled(map: Record<string, string> = {}): Record<string, string> {
  return Object.fromEntries(
    Object.entries(map).map(([k, v]) => [fill(k), fill(v)]),
  );
}

async function expectedFiles(c: Case): Promise<Record<string, string>> {
  const files: Record<string, string> = filled(c.changed);
  if (c.created) {
    const tree = join(data, "expected", c.created);
    for await (const e of walk(tree, { includeDirs: false })) {
      const name = relative(tree, e.path).replace(/_gitignore$/, ".gitignore");
      files[name] = fill(await Deno.readTextFile(e.path));
    }
  }
  return files;
}

/** onPath builds a directory holding only the named programs. */
async function onPath(dir: string, tools: string[]): Promise<string> {
  for (const tool of tools) {
    let target = join(data, "tools", tool);
    if (tool === "git") {
      for (const d of (Deno.env.get("PATH") ?? "").split(":")) {
        target = join(d, "git");
        if (await Deno.stat(target).then(() => true, () => false)) break;
      }
    }
    await Deno.symlink(target, join(dir, tool));
  }
  return dir;
}

for (const c of cases) {
  Deno.test(`wk: ${c.name}`, async () => {
    const root = await Deno.realPath(await Deno.makeTempDir());
    const aside = await Deno.makeTempDir();
    const log = join(aside, "calls");
    try {
      await setUp(root, c.workspace);
      await commit(root, c.commit);
      for (const [dir, ...args] of c.git ?? []) {
        await git(join(root, dir), args);
      }
      await write(root, filled(c.setup));
      await link(root, filled(c.setupLinks));
      const before = await snapshot(root);
      const linksBefore = await linksIn(root);
      const [program, args] = command(c.args);
      const env: Record<string, string> = {
        ...gitEnv,
        ...gitHosts(root),
        WK_CALLS: log,
        USER: "t",
        ...c.env,
      };
      if (c.tools) {
        const bin = join(aside, "bin");
        await Deno.mkdir(bin);
        env.PATH = await onPath(bin, c.tools);
      }
      const run = async () => {
        const out = await new Deno.Command(program, {
          args,
          cwd: join(root, c.cwd),
          env,
        }).output();
        const decode = (b: Uint8Array) => new TextDecoder().decode(b);
        return {
          code: out.code,
          stdout: decode(out.stdout),
          stderr: decode(out.stderr),
        };
      };
      if (c.first) {
        const failed = await run();
        assertEquals(
          failed.code,
          c.first.exit,
          `first exit code; stderr: ${failed.stderr}`,
        );
        assertEquals(
          failed.stdout,
          fill(await read(join("expected", c.first.stdout))),
        );
        for (const s of c.first.stderrIncludes) {
          assertStringIncludes(failed.stderr, s);
        }
        for (const path of c.first.remove) {
          await Deno.remove(join(root, path));
          delete before[path];
          delete linksBefore[path];
        }
        await write(root, c.first.write);
      }
      const { code, stdout, stderr } = await run();
      assertEquals(code, c.exit, `exit code; stderr: ${stderr}`);
      if (c.stdout) {
        assertEquals(stdout, fill(await read(join("expected", c.stdout))));
      }
      if (c.json) {
        assertEquals(
          JSON.parse(stdout),
          JSON.parse(fill(await read(join("expected", c.json)))),
        );
      }
      for (const s of c.stdoutIncludes ?? []) assertStringIncludes(stdout, s);
      for (const s of c.stderrIncludes ?? []) assertStringIncludes(stderr, s);
      for (const s of c.stderrExcludes ?? []) {
        assert(!stderr.includes(s), `stderr has ${s}: ${stderr}`);
      }
      if (c.failing) {
        assertEquals(
          stdout.split("\n").filter((l) => l !== "").map((l) =>
            l.split("\t")[0]
          ),
          c.failing,
          `failing checks; stderr: ${stderr}`,
        );
      }
      assertEquals(
        await snapshot(root),
        { ...before, ...await expectedFiles(c), ...c.first?.write },
        "files after wk",
      );
      assertEquals(
        await linksIn(root),
        { ...linksBefore, ...filled(c.links) },
        "links after wk",
      );
      for (const path of c.absent ?? []) {
        await assertRejects(() => Deno.lstat(join(root, fill(path))));
      }
      for (const [dir, url] of Object.entries(c.origins ?? {})) {
        const origin = await new Deno.Command("git", {
          args: ["config", "--local", "remote.origin.url"],
          cwd: join(root, dir),
          env: gitEnv,
        }).output();
        assertEquals(new TextDecoder().decode(origin.stdout).trim(), url);
      }
      if (c.calls) {
        const made = await Deno.readTextFile(log).catch(() => "");
        assertEquals(
          made.split("\n").filter((l) => l !== "").map((l) =>
            l.replace(root, ".")
          ),
          c.calls,
          "programs run",
        );
      }
      for (const [dir, branch] of Object.entries(c.branches ?? {})) {
        const head = await new Deno.Command("git", {
          args: ["symbolic-ref", "--short", "HEAD"],
          cwd: join(root, dir),
          env: gitEnv,
        }).output();
        assertEquals(new TextDecoder().decode(head.stdout).trim(), branch);
      }
    } finally {
      await Deno.remove(root, { recursive: true });
      await Deno.remove(aside, { recursive: true });
    }
  });
}
