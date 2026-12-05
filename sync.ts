// sync.ts clones missing projects and brings clones up to date. It never
// merges, rebases or discards local changes.
import { join } from "@std/path";
import { badData, Failure, negative } from "./errors.ts";
import { exists, git, readState, Target } from "./repos.ts";
import { Entry, isDirectory, Workspace } from "./workspace.ts";

/** Hosts whose https links are cloned over SSH. */
const sshHosts = new Set([
  "github.com",
  "codeberg.org",
  "gitlab.com",
  "bitbucket.org",
]);

/** Outcome is what happened to one project, and the failure if it is one.
 *
 * Example:
 *   const o: Outcome = { result: "cloned" };
 */
export type Outcome = { result: string; failure?: Failure };

const unavailable = (m: string) => new Failure(m, "unavailable", 69);

/** cloneUrl turns a listed URL into the one to clone. Only forms that cannot
 * make git run another program are accepted.
 *
 * Parameters:
 *   url (string) — the link in the project list
 *
 * Returns:
 *   string — SSH form for the known hosts, otherwise url itself; throws a data
 *   Failure for an unsupported form
 *
 * Example:
 *   cloneUrl("https://github.com/o/r.git"); // "git@github.com:o/r"
 */
export function cloneUrl(url: string): string {
  const web = url.match(/^https:\/\/([^/]+)\/(.+?)\/*$/);
  if (web && sshHosts.has(web[1])) {
    return `git@${web[1]}:${web[2].replace(/\.git$/, "")}`;
  }
  if (/^(https:\/\/|ssh:\/\/|git@[A-Za-z0-9.-]+:(?!:))/.test(url)) return url;
  throw badData(`unsupported URL ${url}`);
}

/** clone clones one listed project unless something is already there.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   e (Entry) — the project
 *   named (boolean) — whether the caller asked for it by name
 *
 * Returns:
 *   Promise<Outcome> — cloned, present, no-url or failed
 *
 * Example:
 *   (await clone(w, w.entries[0], true)).result; // "cloned"
 */
export async function clone(
  w: Workspace,
  e: Entry,
  named: boolean,
): Promise<Outcome> {
  const dir = join(w.root, e.name);
  if (await isDirectory(dir)) return { result: "present" };
  if (e.url === null) {
    return {
      result: "no-url",
      failure: named ? negative("no URL is listed") : undefined,
    };
  }
  const url = cloneUrl(e.url);
  // Git would remove nothing it did not make, but say plainly what is wrong.
  if (await exists(dir)) throw badData("exists and is not a directory");
  const out = await git(w.root, ["clone", "-q", "--", url, e.name]);
  if (out.success) return { result: "cloned" };
  return { result: "failed", failure: unavailable(out.reason) };
}

/** pull fetches one clone and fast-forwards its branch to the upstream.
 *
 * Parameters:
 *   t (Target) — a directory holding .git
 *
 * Returns:
 *   Promise<Outcome> — updated, current, no-upstream, diverged, blocked or
 *   failed; throws a data Failure when git cannot read the repository
 *
 * Example:
 *   (await pull({ name: ".", path: root, kind: "workspace" })).result;
 */
export async function pull(t: Target): Promise<Outcome> {
  await readState(t.path);
  const fetched = await git(t.path, ["fetch", "-q"]);
  if (!fetched.success) {
    return { result: "failed", failure: unavailable(fetched.reason) };
  }
  const { ahead, behind } = await readState(t.path);
  if (ahead === null || behind === null) return { result: "no-upstream" };
  if (behind === 0) return { result: "current" };
  if (ahead > 0) {
    return {
      result: "diverged",
      failure: negative(
        `diverged from upstream, ${ahead} ahead, ${behind} behind`,
      ),
    };
  }
  const merged = await git(t.path, [
    "merge",
    "-q",
    "--ff-only",
    "--no-autostash",
    "--no-overwrite-ignore",
    "@{upstream}",
  ]);
  if (merged.success) return { result: "updated" };
  if (/overwritten|unmerged|unfinished|not concluded/.test(merged.reason)) {
    return {
      result: "blocked",
      failure: negative(`local changes are in the way: ${merged.reason}`),
    };
  }
  return { result: "failed", failure: badData(merged.reason) };
}
