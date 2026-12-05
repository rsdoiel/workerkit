// check.ts is wk release check: it reads the files a release is cut from, and
// the state of the project's repository, and says where they disagree. Nothing
// is written.
import { join } from "@std/path";
import { compare, parse } from "@std/semver";
import { Change as Difference, codemetaSync } from "./codemeta.ts";
import { loadConfig } from "./config.ts";
import { asFailure, Failure, noInput, usage } from "./errors.ts";
import { goDirective } from "./gomod.ts";
import { moduleDirs, selectProjects } from "./modules.ts";
import { git } from "./repos.ts";
import { lines, Result } from "./result.ts";
import {
  currentProject,
  parseCodeMeta,
  readIfPresent,
  Workspace,
} from "./workspace.ts";

/** CheckResult is how one check ended: skipped when it does not apply, error
 * when it could not be run. */
export type CheckResult = "ok" | "failed" | "skipped" | "error";

/** Check is one check and its outcome.
 *
 * Example:
 *   const c: Check = { check: "tag", result: "failed", message: "v1.0.0 is already tagged here" };
 */
export type Check = { check: string; result: CheckResult; message?: string };

/** A check returns the problems it found, or undefined if it does not apply.
 * It throws a Failure when it cannot be run. */
type Run = () => Promise<string[] | undefined>;

/** versionIn reads the version a version.go or version.ts file carries.
 *
 * Parameters:
 *   name (string) — "version.go" or "version.ts"
 *   text (string) — the file contents
 *
 * Returns:
 *   string | undefined — undefined when no version is found
 *
 * Example:
 *   versionIn("version.go", 'const (\n\tVersion = "1.0.0"\n)\n'); // "1.0.0"
 */
export function versionIn(name: string, text: string): string | undefined {
  const pattern = name.endsWith(".go")
    ? /^\s*(?:const\s+)?Version\s*=\s*"([^"]*)"/m
    : /(?:^|[\s,])version(?:\s*:\s*string)?\s*=\s*["']([^"']*)["']/m;
  return text.match(pattern)?.[1];
}

/** today is the local date as YYYY-MM-DD. */
function today(): string {
  const now = new Date();
  const two = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${
    two(now.getDate())
  }`;
}

/** fullVersion gives a Go version all three of its numbers. */
const fullVersion = (v: string) => /^\d+\.\d+$/.test(v) ? `${v}.0` : v;

const unavailable = (m: string) => new Failure(m, "unavailable", 69);

/** goInUse asks go for the version a release would be built with. */
async function goInUse(dir: string): Promise<string> {
  let out: Deno.CommandOutput;
  try {
    out = await new Deno.Command("go", {
      args: ["env", "GOVERSION"],
      cwd: dir,
      stdin: "null",
      stdout: "piped",
      stderr: "piped",
    }).output();
  } catch (err) {
    throw unavailable(`go cannot be run: ${(err as Error).message}`);
  }
  const said = new TextDecoder().decode(out.stdout).trim();
  const version = said.match(/^go(\d+\.\d+(?:\.\d+)?)$/)?.[1];
  if (!out.success || version === undefined) {
    throw unavailable(
      `go env GOVERSION reports no release version: ${said || "nothing"}`,
    );
  }
  return fullVersion(version);
}

/** Origin is what the origin repository says about the branch and the tag.
 * url is false when there is no origin. */
type Origin = { url: boolean; head?: string; tag?: string };

/** readStatus lists the changed tracked files and the untracked paths that are
 * not ignored. */
async function readStatus(dir: string) {
  const out = await git(dir, [
    "--no-optional-locks",
    "status",
    "--porcelain",
    "-z",
    "--untracked-files=normal",
  ]);
  if (!out.success) throw noInput(`git status: ${out.reason}`);
  const changed: string[] = [];
  const untracked: string[] = [];
  const fields = out.stdout.split("\0");
  for (let i = 0; i < fields.length; i++) {
    if (fields[i] === "") continue;
    const state = fields[i].slice(0, 2);
    (state === "??" ? untracked : changed).push(fields[i].slice(3));
    // A rename or copy is followed by the name it came from.
    if (/[RC]/.test(state)) i++;
  }
  return { changed, untracked };
}

/** releaseCheck runs wk release check.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   args (string[]) — a project name; without one, the project containing the
 *   current directory
 *
 * Returns:
 *   Promise<Result> — a line for each failed check, with status 1 if there is
 *   one; failures holds what kept a check from running
 *
 * Example:
 *   (await releaseCheck(w, ["alpha"])).status;
 */
export async function releaseCheck(
  w: Workspace,
  args: string[],
): Promise<Result> {
  const name = args[0] ??
    currentProject(w, await Deno.realPath(Deno.cwd()))?.name;
  if (name === undefined) {
    throw usage("release check needs NAME outside a project");
  }
  await loadConfig(w.root);
  await selectProjects(w, [name]);
  const dir = join(w.root, name);
  const read = (file: string) => readIfPresent(join(dir, file));

  const failures: Failure[] = [];
  const warnings: string[] = [];
  const fail = (err: unknown) => {
    const f = asFailure(err);
    const message = f.message.startsWith(name)
      ? f.message
      : `${name}: ${f.message}`;
    if (!failures.some((g) => g.message === message)) {
      failures.push(new Failure(message, f.kind, f.code));
    }
  };

  // codemeta.json and the repository are needed by most checks. What is wrong
  // with either is reported once; the checks that need it end in error.
  let meta: Record<string, unknown> | undefined;
  let version: string | null = null;
  try {
    const text = await read("codemeta.json");
    if (text === undefined) throw noInput(`${name}/codemeta.json: not found`);
    version = parseCodeMeta(text, `${name}/codemeta.json`).version || null;
    meta = JSON.parse(text);
  } catch (err) {
    fail(err);
  }
  const top = await git(dir, ["rev-parse", "--show-prefix"]);
  const isRepository = top.success && top.stdout.trim() === "";
  if (!isRepository) fail(noInput(`${name}: not a Git repository`));

  const blocked = Symbol("blocked");
  const needMeta = () => {
    if (!meta) throw blocked;
    return meta;
  };
  const needRepository = () => {
    if (!isRepository) throw blocked;
  };
  const member = (key: string) => {
    const v = needMeta()[key];
    return typeof v === "string" ? v.trim() : "";
  };
  const needVersion = () => {
    needMeta();
    return version;
  };

  let asked: Promise<Origin> | undefined;
  /** origin asks the origin repository once, for both checks that need it. */
  const origin = () =>
    asked ??= (async (): Promise<Origin> => {
      if (!(await git(dir, ["remote", "get-url", "origin"])).success) {
        return { url: false };
      }
      const branch = await git(dir, ["symbolic-ref", "-q", "--short", "HEAD"]);
      const head = `refs/heads/${branch.stdout.trim()}`;
      const tag = `refs/tags/v${version}`;
      const out = await git(dir, ["ls-remote", "origin", head, tag]);
      if (!out.success) {
        throw unavailable(`cannot reach origin: ${out.reason}`);
      }
      const refs = new Map(
        out.stdout.split("\n").map((l) =>
          l.split("\t").reverse() as [string, string]
        ),
      );
      return { url: true, head: refs.get(head), tag: refs.get(tag) };
    })();

  const checks: [string, Run][] = [
    ["version", () => {
      needMeta();
      return Promise.resolve(
        version ? [] : ["codemeta.json has no version"],
      );
    }],
    ["version-file", async () => {
      const v = needVersion();
      if (!v) return undefined;
      const found: string[] = [];
      let applies = false;
      // A go.mod at the root makes Go the primary language, which owns the
      // version; parts in another language need no version file of their own.
      const isGo = await read("go.mod") !== undefined;
      for (
        const [file, markers] of [
          ["version.go", ["go.mod"]],
          ["version.ts", ["deno.json", "deno.jsonc"]],
        ] as const
      ) {
        const text = await read(file);
        if (text !== undefined) {
          applies = true;
          const has = versionIn(file, text);
          if (has !== v) {
            found.push(`${file} has ${has ?? "no version"}, not ${v}`);
          }
          continue;
        }
        if (isGo && file !== "version.go") continue;
        for (const marker of markers) {
          if (await read(marker) === undefined) continue;
          applies = true;
          found.push(`there is ${marker} but no ${file}`);
          break;
        }
      }
      return applies ? found : undefined;
    }],
    ["citation", async () => {
      const v = needVersion();
      if (!v) return undefined;
      const text = await read("CITATION.cff");
      if (text === undefined) return ["there is no CITATION.cff"];
      const field = (key: string) =>
        text.match(new RegExp(`^${key}:[ \\t]*["']?([^"'\\s]*)`, "m"))?.[1] ??
          "";
      const found: string[] = [];
      if (field("version") !== v) {
        found.push(`CITATION.cff has version '${field("version")}', not ${v}`);
      }
      const published = member("datePublished");
      if (field("date-released") !== published) {
        found.push(
          `CITATION.cff has date-released '${
            field("date-released")
          }', datePublished is '${published}'`,
        );
      }
      return found;
    }],
    ["date", () => {
      const now = today();
      return Promise.resolve(
        ["datePublished", "dateModified"].filter((k) => member(k) !== now)
          .map((k) => `${k} is '${member(k)}', today is ${now}`),
      );
    }],
    ["installer", async () => {
      const v = needVersion();
      if (!v) return undefined;
      const found: string[] = [];
      let applies = false;
      for (const file of ["installer.sh", "installer.ps1"]) {
        const text = await read(file);
        if (text === undefined) continue;
        applies = true;
        const has = text.match(/VERSION *= *"([^"]*)"/)?.[1];
        if (has !== v && has !== "latest") {
          found.push(`${file} has ${has ?? "no version"}, not ${v} or latest`);
        }
      }
      return applies ? found : undefined;
    }],
    ["tag", async () => {
      const v = needVersion();
      needRepository();
      if (!v) return undefined;
      const local = await git(dir, [
        "rev-parse",
        "-q",
        "--verify",
        `refs/tags/v${v}`,
      ]);
      const found = local.success ? [`v${v} is already tagged here`] : [];
      try {
        if ((await origin()).tag) {
          found.push(`v${v} is already tagged on origin`);
        }
      } catch (err) {
        if (found.length === 0) throw err;
        fail(err);
      }
      return found;
    }],
    ["notes", async () => {
      const notes = member("releaseNotes");
      needRepository();
      if (!notes) return ["codemeta.json has no releaseNotes"];
      const tags = await git(dir, [
        "tag",
        "--list",
        "v*",
        "--sort=-v:refname",
      ]);
      if (!tags.success) throw noInput(`git tag: ${tags.reason}`);
      const last = tags.stdout.split("\n")[0];
      if (!last || last === `v${version}`) return [];
      const then = await git(dir, ["show", `${last}:codemeta.json`]);
      // A tag without a readable codemeta.json has nothing to compare with.
      if (!then.success) return [];
      let before: unknown;
      try {
        before = JSON.parse(then.stdout)?.releaseNotes;
      } catch {
        return [];
      }
      return typeof before === "string" && before.trim() === notes
        ? [`releaseNotes are the same as ${last}'s`]
        : [];
    }],
    ["requirements", async () => {
      needMeta();
      const sync = await codemetaSync(w, [name], false);
      warnings.push(
        ...(sync.notes ?? []).filter((n) => n.startsWith("warning:")),
      );
      const modules = (sync.data as {
        modules: { dir: string; changes: Difference[] }[];
      }).modules;
      const found = modules.flatMap((m) =>
        m.changes.map((c) =>
          c.from === undefined
            ? `${m.dir}: ${c.field}: ${c.to} is not listed`
            : `${m.dir}: ${c.field}: ${c.from} should be ${c.to}`
        )
      );
      if (sync.failures.length > 0) {
        sync.failures.forEach(fail);
        if (found.length === 0) throw blocked;
      }
      return modules.length > 0 ? found : undefined;
    }],
    ["go-version", async () => {
      const root = await read("go.mod");
      if (root === undefined) return undefined;
      const stated = goDirective(root);
      if (stated === undefined) return ["go.mod has no go line"];
      const want = fullVersion(stated);
      const inUse = await goInUse(dir);
      const found: string[] = [];
      if (compare(parse(want), parse(inUse)) < 0) {
        found.push(`go.mod says go ${want}, the Go in use is ${inUse}`);
      }
      for (const below of (await moduleDirs(w.root, name)).slice(1)) {
        const text = await Deno.readTextFile(join(w.root, below, "go.mod"));
        const has = goDirective(text);
        if (has === undefined || fullVersion(has) !== want) {
          found.push(
            `${below}/go.mod says go ${
              has ?? "nothing"
            }, go.mod says ${stated}`,
          );
        }
      }
      return found;
    }],
    ["committed", async () => {
      needRepository();
      const { changed, untracked } = await readStatus(dir);
      warnings.push(
        ...untracked.map((p) => `warning: ${name}: untracked: ${p}`),
      );
      const found = changed.length > 0
        ? [`uncommitted changes: ${changed.join(", ")}`]
        : [];
      const branch = await git(dir, ["symbolic-ref", "-q", "--short", "HEAD"]);
      if (!branch.success) return [...found, "HEAD is not on a branch"];
      const on = branch.stdout.trim();
      try {
        const there = await origin();
        const here = await git(dir, ["rev-parse", "HEAD"]);
        if (!there.url) found.push("there is no origin");
        else if (!there.head) found.push(`there is no branch ${on} on origin`);
        else if (there.head !== here.stdout.trim()) {
          found.push(
            `HEAD is not the tip of origin/${on}: push, or pull first`,
          );
        }
      } catch (err) {
        if (found.length === 0) throw err;
        fail(err);
      }
      return found;
    }],
  ];

  const done: Check[] = [];
  for (const [check, run] of checks) {
    try {
      const found = await run();
      if (found === undefined) done.push({ check, result: "skipped" });
      else if (found.length === 0) done.push({ check, result: "ok" });
      else {
        done.push({ check, result: "failed", message: found.join("; ") });
      }
    } catch (err) {
      if (err !== blocked) fail(err);
      done.push({ check, result: "error" });
    }
  }

  const count = (r: CheckResult) => done.filter((c) => c.result === r).length;
  const counts = {
    checks: done.length,
    failed: count("failed"),
    skipped: count("skipped"),
    errors: count("error"),
  };
  return {
    text: lines(
      done.filter((c) => c.result === "failed").map((c) =>
        `${c.check}\t${c.message}`
      ),
    ),
    data: { project: name, version, checks: done, counts },
    failures,
    notes: [
      ...warnings,
      `${counts.checks} checks, ${counts.failed} failed, ${counts.skipped} skipped, ${counts.errors} not run`,
    ],
    status: counts.failed > 0 ? 1 : 0,
  };
}
