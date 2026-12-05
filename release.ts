// release.ts is wk release order: the Go modules that need a release because
// their requirements changed, ordered so that each is released only once.
import { join } from "@std/path";
import { loadConfig } from "./config.ts";
import { asFailure, badData, Failure, noInput } from "./errors.ts";
import { GoMod, latestRelease, locateModule, parseGoMod } from "./gomod.ts";
import { findModules, Module, selectProjects } from "./modules.ts";
import { git } from "./repos.ts";
import { Result } from "./result.ts";
import { Workspace } from "./workspace.ts";

/** Change is one direct requirement that differs from the latest release.
 * A missing from means it was added, a missing to that it was removed.
 *
 * Example:
 *   const c: Change = { path: "github.com/me/fountain", from: "v1.0.4", to: "v1.0.5" };
 */
export type Change = { path: string; from?: string; to?: string };

/** Candidate is a module that may need a release.
 *
 * Example:
 *   const c: Candidate = { module: "github.com/me/fdx", name: "fdx", dir: "fdx",
 *     lastRelease: "v1.0.6", changes: [], uses: [], direct: [] };
 */
export type Candidate = {
  module: string;
  name: string;
  dir: string;
  /** lastRelease is the latest release tag, or undefined if never released. */
  lastRelease?: string;
  changes: Change[];
  /** uses holds every requirement under the prefix, direct or indirect. */
  uses: string[];
  /** direct holds the direct requirements under the prefix. */
  direct: string[];
};

/** Release is one entry of the release list. */
export type Release = {
  order: number;
  stage: number;
  name: string;
  dir: string;
  module: string;
  lastRelease: string;
  changes: Change[];
  /** after names the listed modules to release before this one. */
  after: string[];
};

/** Pending is a never-released module that requires a listed one. */
export type Pending = {
  name: string;
  dir: string;
  module: string;
  after: string[];
};

/** Plan is the ordered release list.
 *
 * Example:
 *   const p: Plan = { modules: [], unreleased: [], cycle: [] };
 */
export type Plan = {
  modules: Release[];
  unreleased: Pending[];
  /** cycle names modules that cannot be ordered. */
  cycle: string[];
};

/** requirementChanges compares the requirements of two go.mod files,
 * reporting those that are direct in either and differ in version. The go and
 * toolchain directives and indirect requirements are ignored.
 *
 * Parameters:
 *   before (GoMod) — go.mod at the latest release
 *   now (GoMod) — go.mod as it is now
 *
 * Returns:
 *   Change[] — the differences, sorted by module path
 *
 * Example:
 *   requirementChanges(parseGoMod("require a.io/b v1.0.0"), parseGoMod("require a.io/b v1.1.0"));
 *   // => [{ path: "a.io/b", from: "v1.0.0", to: "v1.1.0" }]
 */
export function requirementChanges(before: GoMod, now: GoMod): Change[] {
  const versions = (m: GoMod) =>
    new Map(m.requires.map((r) => [r.path, r.version]));
  const was = versions(before), is = versions(now);
  const direct = new Set(
    [...before.requires, ...now.requires].filter((r) => !r.indirect).map((r) =>
      r.path
    ),
  );
  return [...direct].sort().flatMap((path) => {
    const from = was.get(path), to = is.get(path);
    return from === to ? [] : [{ path, from, to }];
  });
}

/** planReleases chooses the modules that need a release and orders them. A
 * released module needs one if its requirements changed, or if it directly
 * requires a module that needs one. Each is put in the earliest stage that
 * follows every listed module it requires; modules of one stage do not depend
 * on each other.
 *
 * Parameters:
 *   candidates (Candidate[]) — every module of the workspace
 *
 * Returns:
 *   Plan — releases in order, never-released dependants, and any cycle
 *
 * Example:
 *   const plan = planReleases(candidates);
 *   plan.modules.map((m) => m.name); // ["fdx", "osf", "scripttool"]
 */
export function planReleases(candidates: Candidate[]): Plan {
  const listed = new Map<string, Candidate>();
  const released = candidates.filter((c) => c.lastRelease !== undefined);
  for (const c of released) {
    if (c.changes.length > 0) listed.set(c.module, c);
  }
  for (let grew = true; grew;) {
    grew = false;
    for (const c of released) {
      if (!listed.has(c.module) && c.direct.some((p) => listed.has(p))) {
        listed.set(c.module, c);
        grew = true;
      }
    }
  }

  const afterOf = (c: Candidate) =>
    [...new Set(c.uses)].filter((p) => p !== c.module && listed.has(p)).sort();
  const byName = (a: { module: string }, b: { module: string }) =>
    a.module.toLowerCase() < b.module.toLowerCase() ? -1 : 1;

  const modules: Release[] = [];
  const placed = new Set<string>();
  let waiting = [...listed.values()].sort(byName);
  for (let stage = 1; waiting.length > 0; stage++) {
    const ready = waiting.filter((c) => afterOf(c).every((p) => placed.has(p)));
    if (ready.length === 0) break;
    for (const c of ready) {
      modules.push({
        order: modules.length + 1,
        stage,
        name: c.name,
        dir: c.dir,
        module: c.module,
        lastRelease: c.lastRelease!,
        changes: c.changes,
        after: afterOf(c),
      });
    }
    for (const c of ready) placed.add(c.module);
    waiting = waiting.filter((c) => !placed.has(c.module));
  }

  const unreleased = candidates.filter((c) =>
    c.lastRelease === undefined && c.direct.some((p) => listed.has(p))
  ).sort(byName).map((c) => ({
    name: c.name,
    dir: c.dir,
    module: c.module,
    after: afterOf(c),
  }));

  return { modules, unreleased, cycle: waiting.map((c) => c.module) };
}

/** renderMarkdown writes a plan as a Markdown document.
 *
 * Parameters:
 *   plan (Plan) — from planReleases
 *   prefix (string) — module prefix, dropped from the names of listed modules
 *
 * Returns:
 *   string — Markdown, without a trailing newline
 *
 * Example:
 *   console.log(renderMarkdown(plan, "github.com/me/"));
 */
export function renderMarkdown(plan: Plan, prefix: string): string {
  const short = (p: string) =>
    p.startsWith(prefix) ? p.slice(prefix.length) : p;
  const list = (paths: string[]) => paths.map(short).join(", ");
  const out = ["# Go modules to release", ""];
  if (plan.modules.length === 0) {
    out.push(
      plan.cycle.length > 0
        ? "No modules could be ordered."
        : "No modules need a release.",
      "",
    );
  } else {
    out.push(
      "Release the stages in order. Modules within a stage do not depend on each",
      "other. Before releasing a module, require the new versions of the modules",
      "it comes after.",
      "",
    );
  }
  let stage = 0;
  for (const m of plan.modules) {
    if (m.stage !== stage) {
      if (stage > 0) out.push("");
      stage = m.stage;
      out.push(`## Stage ${stage}`, "");
    }
    out.push(
      `${m.order}. **${m.name}** (\`${m.dir}\`), last release ${m.lastRelease}`,
    );
    if (m.after.length > 0) out.push(`    - after: ${list(m.after)}`);
    for (const c of m.changes) {
      const what = c.from === undefined
        ? `added ${c.to}`
        : c.to === undefined
        ? `removed ${c.from}`
        : `${c.from} → ${c.to}`;
      out.push(`    - \`${c.path}\` ${what}`);
    }
    if (m.changes.length === 0) {
      out.push("    - requirements unchanged; listed for the releases above");
    }
  }
  if (stage > 0) out.push("");
  if (plan.unreleased.length > 0) {
    out.push(
      "## Never released",
      "",
      "Not ordered, but they require a module listed above.",
      "",
    );
    for (const m of plan.unreleased) {
      out.push(`- **${m.name}** (\`${m.dir}\`): ${list(m.after)}`);
    }
    out.push("");
  }
  return out.join("\n").trimEnd();
}

/** readCandidate compares a module's go.mod with the one at its latest release
 * tag in the local clone. */
async function readCandidate(
  w: Workspace,
  m: Module,
  prefix: string,
  notes: string[],
): Promise<Candidate> {
  // Git is run from the project and moved down, so that a project which is not
  // a repository is not answered for by the workspace's.
  const below = m.dir.slice(m.project.length + 1) || ".";
  const ask = async (...args: string[]) => {
    const out = await git(join(w.root, m.project), ["-C", below, ...args]);
    if (!out.success) throw noInput(`${m.dir}: git ${args[0]}: ${out.reason}`);
    return out.stdout;
  };
  const own = m.mod.requires.filter((r) => r.path.startsWith(prefix));
  const c: Candidate = {
    module: m.mod.module,
    name: m.mod.module.slice(prefix.length),
    dir: m.dir,
    changes: [],
    uses: own.map((r) => r.path),
    direct: own.filter((r) => !r.indirect).map((r) => r.path),
  };
  const where = locateModule(m.mod.module);
  // The module must sit in its own repository, or the tags are not its own.
  const sub = (await ask("rev-parse", "--show-prefix")).trim();
  if (
    sub !== where.tagPrefix &&
    !(where.major >= 2 && sub === `${where.tagPrefix}v${where.major}/`)
  ) {
    notes.push(`warning: ${m.dir}: not at the expected place in a repository`);
    return { ...c, direct: [] };
  }
  const tags = (await ask("tag", "--list")).split("\n");
  const latest = latestRelease(tags, where);
  if (latest === undefined) return c;
  c.lastRelease = where.tagPrefix + latest;
  const before = parseGoMod(await ask("show", `${c.lastRelease}:./go.mod`));
  c.changes = requirementChanges(before, m.mod);
  return c;
}

/** releaseOrder runs wk release order. Tags are those of the local clones.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *
 * Returns:
 *   Promise<Result> — Markdown text; a data Failure names any cycle
 *
 * Example:
 *   console.log((await releaseOrder(w)).text);
 */
export async function releaseOrder(w: Workspace): Promise<Result> {
  const { modulePrefix: prefix } = await loadConfig(w.root);
  const projects = await selectProjects(w, []);
  const failures: Failure[] = [];
  const notes: string[] = [];
  const candidates = new Map<string, Candidate>();
  for (const m of await findModules(w, projects, prefix, failures)) {
    if (candidates.has(m.mod.module)) {
      notes.push(`warning: ${m.dir}: second copy of ${m.mod.module}, skipped`);
      continue;
    }
    try {
      candidates.set(m.mod.module, await readCandidate(w, m, prefix, notes));
    } catch (err) {
      failures.push(asFailure(err));
    }
  }
  const plan = planReleases([...candidates.values()]);
  if (plan.cycle.length > 0) {
    failures.push(
      badData(`dependency cycle, cannot order: ${plan.cycle.join(", ")}`),
    );
  }
  return {
    text: renderMarkdown(plan, prefix) + "\n",
    data: {
      modules: plan.modules,
      unreleased: plan.unreleased,
      counts: { checked: candidates.size, releases: plan.modules.length },
    },
    failures,
    notes,
  };
}
