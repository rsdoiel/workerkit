// repos.ts finds the Git repositories of a workspace and reads their state.
// Nothing here changes a repository or contacts a remote on its own.
import { dirname, join } from "@std/path";
import { badData, Failure } from "./errors.ts";
import { isDirectory, Workspace } from "./workspace.ts";

/** Directories not searched for unlisted repositories; hidden ones are skipped too. */
const skipped = new Set([
  "Reference",
  "tmp",
  "node_modules",
  "vendor",
  "testdata",
]);
/** How many directory levels below the root are searched. */
const depth = 3;

/** Target is a repository, or listed project, to report on.
 *
 * Example:
 *   const t: Target = { name: ".", path: "/home/me/lab", kind: "workspace" };
 */
export type Target = {
  name: string;
  path: string;
  kind: "workspace" | "project" | "unlisted";
};

/** Status is the state of one repository.
 *
 * Example:
 *   const s: Status = { name: "a", state: "clean", branch: "main", ahead: 0, behind: 0, kind: "project" };
 */
export type Status = {
  name: string;
  state: "clean" | "dirty" | "not-git" | "missing";
  branch: string | null;
  ahead: number | null;
  behind: number | null;
  kind: Target["kind"];
};

/** exists reports whether anything, even a dangling link, is at path.
 *
 * Parameters:
 *   path (string) — the path to test
 *
 * Returns:
 *   Promise<boolean>
 *
 * Example:
 *   await exists("/tmp"); // true
 */
export async function exists(path: string): Promise<boolean> {
  try {
    await Deno.lstat(path);
    return true;
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) return false;
    throw err;
  }
}

async function search(
  root: string,
  prefix: string,
  level: number,
  found: string[],
  warn: (f: unknown) => void,
) {
  try {
    for await (const e of Deno.readDir(join(root, prefix))) {
      if (!e.isDirectory || e.name.startsWith(".") || skipped.has(e.name)) {
        continue;
      }
      const name = prefix ? `${prefix}/${e.name}` : e.name;
      if (await exists(join(root, name, ".git"))) found.push(name);
      if (level < depth) await search(root, name, level + 1, found, warn);
    }
  } catch (err) {
    warn(err);
  }
}

/** targets lists the workspace repository, the listed projects, then the
 * unlisted repositories sorted by path.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   warn (function) — told of each directory that could not be searched
 *
 * Returns:
 *   Promise<Target[]>
 *
 * Example:
 *   const all = await targets(w, console.error);
 */
export async function targets(
  w: Workspace,
  warn: (f: unknown) => void,
): Promise<Target[]> {
  const result: Target[] = [];
  if (await exists(join(w.root, ".git"))) {
    result.push({ name: ".", path: w.root, kind: "workspace" });
  }
  const listed = new Set(w.entries.map((e) => e.name));
  for (const name of listed) {
    result.push({ name, path: join(w.root, name), kind: "project" });
  }
  const found: string[] = [];
  await search(w.root, "", 1, found, warn);
  for (const name of found.sort()) {
    if (!listed.has(name)) {
      result.push({ name, path: join(w.root, name), kind: "unlisted" });
    }
  }
  return result;
}

/** parseStatus reads `git status --porcelain=v2 --branch` output.
 *
 * Parameters:
 *   text (string) — the command's standard output
 *
 * Returns:
 *   object — state, branch, ahead and behind
 *
 * Example:
 *   parseStatus("# branch.head main\n").state; // "clean"
 */
export function parseStatus(
  text: string,
): Pick<Status, "state" | "branch" | "ahead" | "behind"> {
  const lines = text.split("\n").filter((l) => l !== "");
  const head = text.match(/^# branch\.head (.+)$/m)?.[1];
  const ab = text.match(/^# branch\.ab \+(\d+) -(\d+)$/m);
  return {
    state: lines.some((l) => !l.startsWith("#")) ? "dirty" : "clean",
    branch: head === undefined || head === "(detached)" ? null : head,
    ahead: ab ? Number(ab[1]) : null,
    behind: ab ? Number(ab[2]) : null,
  };
}

/** GitResult is how a git command ended.
 *
 * Example:
 *   const r: GitResult = { success: false, code: 128, stdout: "", reason: "fatal: no" };
 */
export type GitResult = {
  success: boolean;
  code: number;
  stdout: string;
  reason: string;
};

/** git runs a git command in a directory. Git answers only for that
 * directory's repository, speaks English and never prompts on the terminal.
 *
 * Parameters:
 *   dir (string) — the directory to run in
 *   args (string[]) — the arguments to git
 *   input (string) — what to give git on standard input, if anything
 *
 * Returns:
 *   Promise<GitResult> — reason is the line of standard error that best
 *   explains a failure; throws an unavailable Failure when there is no git
 *
 * Example:
 *   (await git(root, ["fetch", "-q"])).success;
 */
export async function git(
  dir: string,
  args: string[],
  input?: string,
): Promise<GitResult> {
  // Variables set by a calling Git hook must not redirect us, and a damaged
  // .git must not let Git answer for the repository above.
  const env = Deno.env.toObject();
  delete env.GIT_DIR;
  delete env.GIT_WORK_TREE;
  delete env.GIT_INDEX_FILE;
  env.GIT_CEILING_DIRECTORIES = dirname(await Deno.realPath(dir));
  env.GIT_TERMINAL_PROMPT = "0";
  env.LC_ALL = "C";
  let out: Deno.CommandOutput;
  try {
    const child = new Deno.Command("git", {
      args,
      cwd: dir,
      clearEnv: true,
      env,
      stdin: input === undefined ? "null" : "piped",
      stdout: "piped",
      stderr: "piped",
    }).spawn();
    const done = child.output();
    if (input !== undefined) {
      const writer = child.stdin.getWriter();
      await writer.write(new TextEncoder().encode(input));
      await writer.close();
    }
    out = await done;
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) {
      throw new Failure("git was not found", "unavailable", 69);
    }
    throw err;
  }
  const decode = (b: Uint8Array) => new TextDecoder().decode(b);
  const errors = decode(out.stderr).trim().split("\n");
  return {
    success: out.success,
    code: out.code,
    stdout: decode(out.stdout),
    reason: errors.find((l) => /^(fatal|error):/.test(l)) ?? errors[0],
  };
}

/** readState asks git for the state of the repository in a directory.
 *
 * Parameters:
 *   dir (string) — a directory holding .git
 *
 * Returns:
 *   Promise<object> — as parseStatus; throws a data Failure when git cannot
 *   read the repository
 *
 * Example:
 *   (await readState(root)).branch; // "main"
 */
export async function readState(dir: string) {
  const out = await git(dir, [
    "--no-optional-locks",
    "status",
    "--porcelain=v2",
    "--branch",
  ]);
  if (!out.success) throw badData(out.reason);
  return parseStatus(out.stdout);
}

/** status reads the state of one target.
 *
 * Parameters:
 *   t (Target) — the repository or listed project
 *
 * Returns:
 *   Promise<Status> — throws a Failure when git cannot read the repository
 *
 * Example:
 *   (await status({ name: ".", path: root, kind: "workspace" })).state;
 */
export async function status(t: Target): Promise<Status> {
  const none = { branch: null, ahead: null, behind: null };
  const as = (s: Omit<Status, "name" | "kind">): Status => ({
    name: t.name,
    ...s,
    kind: t.kind,
  });
  if (!await isDirectory(t.path)) return as({ state: "missing", ...none });
  if (!await exists(join(t.path, ".git"))) {
    return as({ state: "not-git", ...none });
  }
  return as(await readState(t.path));
}
