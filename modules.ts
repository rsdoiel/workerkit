// modules.ts finds the Go modules of the listed projects.
import { join } from "@std/path";
import { asFailure, badData, Failure, negative } from "./errors.ts";
import { GoMod, parseGoMod } from "./gomod.ts";
import { isDirectory, Workspace } from "./workspace.ts";

/** Directories of a project not searched for modules; hidden ones are skipped too. */
const skipped = new Set([
  "node_modules",
  "vendor",
  "testdata",
  "bin",
  "dist",
  "tmp",
]);

/** Module is one go.mod file of a listed project.
 *
 * Example:
 *   const m: Module = { project: "a", dir: "a", text: "module x\n", mod: parseGoMod("module x\n") };
 */
export type Module = {
  project: string;
  /** dir holds go.mod, relative to the workspace root. */
  dir: string;
  text: string;
  mod: GoMod;
};

/** selectProjects picks the listed projects a command is to work on.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   names (string[]) — projects asked for; none means every listed project
 *   that is cloned
 *
 * Returns:
 *   Promise<string[]> — project names; throws a negative Failure for a name
 *   that is not listed or not cloned
 *
 * Example:
 *   await selectProjects(w, []); // ["alpha", "beta"]
 */
export async function selectProjects(
  w: Workspace,
  names: string[],
): Promise<string[]> {
  const listed = new Set(w.entries.map((e) => e.name));
  const wanted: string[] = [];
  for (const name of new Set(names.length > 0 ? names : listed)) {
    if (!listed.has(name)) throw negative(`no project named ${name}`);
    if (await isDirectory(join(w.root, name))) wanted.push(name);
    else if (names.length > 0) throw negative(`${name} is not cloned`);
  }
  return wanted;
}

/** moduleDirs lists the directories of a project that hold go.mod: its root,
 * then those immediately below, sorted.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   project (string) — a project directory
 *
 * Returns:
 *   Promise<string[]> — directories relative to the root
 *
 * Example:
 *   await moduleDirs(w.root, "knowledge"); // ["knowledge", "knowledge/semantic"]
 */
export async function moduleDirs(
  root: string,
  project: string,
): Promise<string[]> {
  const below: string[] = [];
  for await (const e of Deno.readDir(join(root, project))) {
    if (e.isDirectory && !e.name.startsWith(".") && !skipped.has(e.name)) {
      below.push(`${project}/${e.name}`);
    }
  }
  const found: string[] = [];
  for (const dir of [project, ...below.sort()]) {
    for await (const e of Deno.readDir(join(root, dir))) {
      if (e.name === "go.mod" && !e.isDirectory) found.push(dir);
    }
  }
  return found;
}

/** findModules reads the author's modules in some projects.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   projects (string[]) — from selectProjects
 *   prefix (string) — modules whose path does not begin with it are left out
 *   failures (Failure[]) — gains one for each project or go.mod not readable
 *
 * Returns:
 *   Promise<Module[]> — in the order of projects
 *
 * Example:
 *   const mods = await findModules(w, ["alpha"], "github.com/me/", []);
 */
export async function findModules(
  w: Workspace,
  projects: string[],
  prefix: string,
  failures: Failure[],
): Promise<Module[]> {
  const modules: Module[] = [];
  const fail = (path: string, err: unknown) => {
    const f = asFailure(err);
    const message = f.message.startsWith(path)
      ? f.message
      : `${path}: ${f.message}`;
    failures.push(new Failure(message, f.kind, f.code));
  };
  for (const project of projects) {
    let dirs: string[] = [];
    try {
      dirs = await moduleDirs(w.root, project);
    } catch (err) {
      fail(project, err);
    }
    for (const dir of dirs) {
      const path = `${dir}/go.mod`;
      try {
        const text = await Deno.readTextFile(join(w.root, path));
        const mod = parseGoMod(text);
        if (mod.module === "") throw badData(`${path}: no module line`);
        if (mod.module.startsWith(prefix)) {
          modules.push({ project, dir, text, mod });
        }
      } catch (err) {
        fail(path, err);
      }
    }
  }
  return modules;
}
