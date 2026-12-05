// deps.ts is wk deps check: requirements on the author's own modules that are
// older than the latest release on the module's host.
import { Failure } from "./errors.ts";
import { loadConfig } from "./config.ts";
import {
  classify,
  latestRelease,
  locateModule,
  Requirement,
  Status,
} from "./gomod.ts";
import { findModules, selectProjects } from "./modules.ts";
import { git } from "./repos.ts";
import { dash, lines, Result } from "./result.ts";
import { Workspace } from "./workspace.ts";

type Dependency = Requirement & { latest?: string; status: Status };

/** The verdicts shown when no project is named. */
const attention = new Set<Status>(["stale", "replaced", "unknown"]);

/** remoteTags lists a repository's tags without cloning it. */
async function remoteTags(root: string, repo: string): Promise<string[]> {
  const out = await git(root, [
    "ls-remote",
    "--tags",
    "--refs",
    `https://${repo}`,
  ]);
  if (!out.success) {
    throw new Failure(
      `cannot list tags of ${repo}: ${out.reason}`,
      "unavailable",
      69,
    );
  }
  return out.stdout.split("\n").filter((l) => l !== "").map((l) =>
    l.replace(/^.*refs\/tags\//, "")
  );
}

/** depsCheck runs wk deps check.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   names (string[]) — projects to check, all requirements shown; none means
 *   every cloned project, showing only what needs attention
 *
 * Returns:
 *   Promise<Result> — status 1 when a requirement is stale
 *
 * Example:
 *   (await depsCheck(w, [])).status;
 */
export async function depsCheck(
  w: Workspace,
  names: string[],
): Promise<Result> {
  const { modulePrefix: prefix } = await loadConfig(w.root);
  const projects = await selectProjects(w, names);
  const failures: Failure[] = [];
  const found = await findModules(w, projects, prefix, failures);
  const own = (r: Requirement) => r.path.startsWith(prefix);

  // Each repository's tags are asked for once.
  const repos = [
    ...new Set(
      found.flatMap((m) =>
        m.mod.requires.filter(own).map((r) => locateModule(r.path).repo)
      ),
    ),
  ].sort();
  const answers = await Promise.allSettled(
    repos.map((repo) => remoteTags(w.root, repo)),
  );
  const tags = new Map<string, string[]>();
  answers.forEach((a, i) => {
    if (a.status === "fulfilled") tags.set(repos[i], a.value);
    else if (a.reason instanceof Failure) failures.push(a.reason);
    else throw a.reason;
  });

  const modules: { dir: string; module: string; deps: Dependency[] }[] = [];
  const rows: string[] = [];
  const fixes: string[] = [];
  let checked = 0;
  let stale = 0;
  for (const { dir, mod } of found) {
    const deps: Dependency[] = [];
    for (const r of mod.requires.filter(own)) {
      const where = locateModule(r.path);
      const known = tags.get(where.repo);
      if (known === undefined) continue;
      const latest = latestRelease(known, where);
      const status = mod.replaced.includes(r.path)
        ? "replaced"
        : classify(r.version, latest);
      deps.push({ ...r, latest, status });
      if (names.length > 0 || attention.has(status)) {
        rows.push([dir, r.path, r.version, dash(latest), status].join("\t"));
      }
    }
    if (deps.length === 0) continue;
    modules.push({ dir, module: mod.module, deps });
    checked += deps.length;
    const old = deps.filter((d) => d.status === "stale");
    stale += old.length;
    if (old.length > 0) {
      const wanted = old.map((d) => `${d.path}@${d.latest}`).join(" ");
      fixes.push(`fix: cd ${dir} && go get ${wanted} && go mod tidy`);
    }
  }
  return {
    text: lines(rows),
    data: { modules, counts: { modules: modules.length, checked, stale } },
    failures,
    notes: [
      ...fixes,
      `${modules.length} modules, ${checked} requirements checked, ${stale} stale`,
    ],
    status: stale > 0 ? 1 : 0,
  };
}
