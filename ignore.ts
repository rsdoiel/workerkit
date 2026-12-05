// ignore.ts finds directories a workspace repository should ignore, nested
// repositories and directories marked .ignore_this, and adds them to
// .gitignore.
import { join } from "@std/path";
import { badData, Failure, noInput } from "./errors.ts";
import { replaceFile } from "./files.ts";
import { exists, git } from "./repos.ts";

const comment = "# added by wk repo ignore";

/** Found is a directory that is not ignored, and why it should be.
 *
 * Example:
 *   const f: Found = { path: "tools/x", marker: ".git" };
 */
export type Found = { path: string; marker: ".git" | ".ignore_this" };

/** ignored asks git which of some directories its ignore patterns match. A
 * personal exclude file is not counted.
 *
 * Parameters:
 *   root (string) — the root of the repository
 *   paths (string[]) — directories relative to it
 *
 * Returns:
 *   Promise<Set<string>> — those that are ignored
 *
 * Example:
 *   (await ignored(w.root, ["tmp"])).has("tmp");
 */
export async function ignored(
  root: string,
  paths: string[],
): Promise<Set<string>> {
  if (paths.length === 0) return new Set();
  // "./" keeps a name starting with ":" from being read as pathspec magic.
  const out = await git(root, [
    "-c",
    "core.excludesFile=/dev/null",
    "check-ignore",
    "--no-index",
    "--stdin",
    "-z",
  ], paths.map((p) => `./${p}/\0`).join(""));
  // 1 means that none of them is ignored.
  if (out.code > 1) throw badData(out.reason);
  return new Set(out.stdout.split("\0").map((p) => p.slice(2, -1)));
}

async function submodules(root: string): Promise<Set<string>> {
  const out = await git(root, ["ls-files", "--stage", "-z"]);
  if (!out.success) throw badData(out.reason);
  return new Set(
    out.stdout.split("\0").filter((l) => l.startsWith("160000 "))
      .map((l) => l.slice(l.indexOf("\t") + 1)),
  );
}

async function marker(dir: string): Promise<Found["marker"] | undefined> {
  if (await exists(join(dir, ".git"))) return ".git";
  if (await exists(join(dir, ".ignore_this"))) return ".ignore_this";
}

/** unignored lists the directories below a workspace root that hold .git or
 * .ignore_this and that git does not ignore. It looks inside neither those, nor
 * ignored directories, nor symbolic links. Submodules are left out.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   warn (function) — told of each directory that could not be searched
 *
 * Returns:
 *   Promise<Found[]> — sorted by path; throws a no_input Failure when root is
 *   not a Git repository
 *
 * Example:
 *   (await unignored(w.root, console.error)).map((f) => f.path);
 */
export async function unignored(
  root: string,
  warn: (f: unknown) => void,
): Promise<Found[]> {
  if (!await exists(join(root, ".git"))) {
    throw noInput(`${root} is not a Git repository`);
  }
  const tracked = await submodules(root);
  const found: Found[] = [];
  // One level at a time, so each level costs one question to git.
  let level = [""];
  while (level.length > 0) {
    const below: string[] = [];
    for (const parent of level) {
      try {
        for await (const e of Deno.readDir(join(root, parent))) {
          if (!e.isDirectory || e.name === ".git") continue;
          below.push(parent ? `${parent}/${e.name}` : e.name);
        }
      } catch (err) {
        warn(err);
      }
    }
    const skip = await ignored(root, below);
    level = [];
    for (const path of below) {
      if (skip.has(path) || tracked.has(path)) continue;
      try {
        const why = await marker(join(root, path));
        if (why) found.push({ path, marker: why });
        else level.push(path);
      } catch (err) {
        warn(err);
      }
    }
  }
  return found.sort((a, b) => a.path < b.path ? -1 : 1);
}

/** entry writes the .gitignore line that matches one directory and no other.
 *
 * Parameters:
 *   path (string) — relative to the root, with "/" separators
 *
 * Returns:
 *   string — anchored, with wildcards escaped; throws a data Failure for a
 *   name holding a line break
 *
 * Example:
 *   entry("w[1]"); // "/w\\[1]"
 */
export function entry(path: string): string {
  if (/[\r\n]/.test(path)) {
    throw badData(`cannot write ${JSON.stringify(path)} to .gitignore`);
  }
  return "/" + path.replace(/[\\*?[]/g, "\\$&").replace(/ $/, "\\ ");
}

/** addEntries appends entries to the .gitignore at a root, keeping its text.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   entries (string[]) — lines to add; none leaves the file alone
 *
 * Returns:
 *   Promise<void> — throws an io Failure when the file cannot be written
 *
 * Example:
 *   await addEntries(w.root, [entry("tools/x")]);
 */
export async function addEntries(
  root: string,
  entries: string[],
): Promise<void> {
  if (entries.length === 0) return;
  const path = join(root, ".gitignore");
  let text = "";
  try {
    text = await Deno.readTextFile(path);
  } catch (err) {
    if (!(err instanceof Deno.errors.NotFound)) throw err;
  }
  if (text !== "") text += text.endsWith("\n") ? "\n" : "\n\n";
  text += [comment, ...entries].map((l) => l + "\n").join("");
  try {
    await replaceFile(path, text);
  } catch (err) {
    if (err instanceof Deno.errors.PermissionDenied) throw err;
    throw new Failure((err as Error).message, "io", 74);
  }
}
