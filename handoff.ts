// handoff.ts is wk handoff new: it starts a hand-off, carrying the State Recap
// of the last one forward, and points STATE.md at it. The format is that of
// HANDOFF_FORMAT.md. Everything is checked before anything is written.
import {
  basename,
  dirname,
  join,
  relative,
  resolve,
  SEPARATOR,
} from "@std/path";
import type { Item } from "./create.ts";
import {
  asFailure,
  badData,
  Failure,
  negative,
  noInput,
  usage,
} from "./errors.ts";
import { writeNew } from "./files.ts";
import { lines, Result } from "./result.ts";
import {
  currentProject,
  isDirectory,
  readIfPresent,
  Workspace,
} from "./workspace.ts";

const recapHeading = "## State Recap";
const emptyRecap = [
  recapHeading,
  "Goal",
  "Current State",
  "Known Problems / Open Questions",
  "Active Work / Next Steps",
  "Important Files",
].map((h, i) => i === 0 ? h : `### ${h}`).join("\n\n");
const sessionLog = [
  "## Session Log",
  ...["Investigation", "Decisions", "Changes", "Tests", "Result"].map((h) =>
    `### ${h}`
  ),
].join("\n\n");

/** stateRecap returns the State Recap section of a hand-off, heading included.
 * Headings inside fenced code do not end it.
 *
 * Parameters:
 *   text (string) — the contents of a hand-off
 *
 * Returns:
 *   string | undefined — undefined when there is no such section
 *
 * Example:
 *   stateRecap("## State Recap\n\nA.\n\n## Session Log\n"); // "## State Recap\n\nA."
 */
export function stateRecap(text: string): string | undefined {
  const section: string[] = [];
  let fence = "";
  for (const line of text.split(/\r?\n/)) {
    const mark = line.match(/^(```|~~~)/)?.[1];
    if (fence) {
      if (mark === fence) fence = "";
    } else if (mark) fence = mark;
    else if (/^##?\s/.test(line)) {
      if (section.length > 0) break;
      if (line.trimEnd() !== recapHeading) continue;
      section.push(line);
      continue;
    }
    if (section.length > 0) section.push(line);
  }
  return section.length > 0 ? section.join("\n").trimEnd() : undefined;
}

/** written reports whether a State Recap holds anything but headings. */
const written = (recap: string | undefined) =>
  recap !== undefined &&
  recap.split("\n").some((l) => l.trim() !== "" && !l.startsWith("#"));

/** Scope is a project, or the workspace tier when project is undefined. */
type Scope = { project?: string; dir: string };

const records = (project: string) => `agents/projects/${project}`;

async function findScope(w: Workspace, given?: string): Promise<Scope> {
  let name = given;
  if (name === undefined) {
    const cwd = await Deno.realPath(Deno.cwd());
    const [first, second, third] = relative(w.root, cwd).split(SEPARATOR);
    name = first === "agents" && second === "projects"
      ? third
      : currentProject(w, cwd)?.name;
    if (name === undefined) {
      throw usage("handoff new needs PROJECT or workspace here");
    }
  }
  if (name === "workspace") return { dir: "agents" };
  const known = /^[A-Za-z0-9][\w.-]*$/.test(name) &&
    (w.entries.some((e) => e.name === name) ||
      await isDirectory(join(w.root, records(name))));
  if (!known) throw negative(`no project named ${name}`);
  return { project: name, dir: records(name) };
}

/** Previous is the hand-off STATE.md points at. */
type Previous = { path: string; recap: string; target: string };

async function readState(
  w: Workspace,
  shown: string,
): Promise<Previous | undefined> {
  const link = join(w.root, shown);
  try {
    if (!(await Deno.lstat(link)).isSymlink) {
      throw new Failure(`${shown} is not a symbolic link`, "cant_create", 73);
    }
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) return undefined;
    throw err;
  }
  const target = await Deno.readLink(link);
  const file = resolve(dirname(link), target);
  const text = await readIfPresent(file);
  if (text === undefined) {
    throw noInput(`${shown} points at ${target}, which is not there`);
  }
  const path = relative(w.root, file);
  const recap = stateRecap(text);
  if (recap === undefined) throw badData(`${path}: no State Recap`);
  return { path, recap, target };
}

function document(
  slug: string,
  date: string,
  scope: Scope,
  previous: Previous | undefined,
): string {
  const user = Deno.env.get("USER") ?? "";
  const author = /^[A-Za-z][\w .-]*$/.test(user) ? user : JSON.stringify(user);
  const front = [
    "---",
    `title: "${slug.replaceAll("-", " ")}"`,
    `date: "${date}"`,
    `author: ${author}`,
    'model: ""',
    ...(scope.project === undefined
      ? ["scope: workspace", "projects: []"]
      : ["scope: project", `project: ${scope.project}`]),
    `previous: ${previous?.path ?? '""'}`,
    "---",
  ].join("\n");
  const recap = written(previous?.recap) ? previous!.recap : emptyRecap;
  return `${front}\n\n${recap}\n\n${sessionLog}\n`;
}

/** point makes or moves a symbolic link in one step. */
async function point(link: string, target: string) {
  const next = `${link}.${crypto.randomUUID()}`;
  await Deno.symlink(target, next);
  try {
    await Deno.rename(next, link);
  } catch (err) {
    await Deno.remove(next);
    throw err;
  }
}

/** handoffNew runs wk handoff new.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   args (string[]) — SLUG and, optionally, a project name or "workspace"
 *
 * Returns:
 *   Promise<Result> — an item for the hand-off and one for STATE.md, which is
 *   left alone while the State Recap has no text. Failed checks are thrown and
 *   write nothing.
 *
 * Example:
 *   await handoffNew(w, ["release-prep", "frob"]);
 */
export async function handoffNew(
  w: Workspace,
  args: string[],
): Promise<Result> {
  const [slug, given] = args;
  if (slug === undefined) throw usage("handoff new needs SLUG");
  if (!/^[a-z0-9]+([.-][a-z0-9]+)*$/.test(slug)) {
    throw usage(
      `bad slug ${slug}: use lowercase letters and digits, joined by - or .`,
    );
  }
  const scope = await findScope(w, given);
  const state = `${scope.dir}/STATE.md`;
  const previous = await readState(w, state);

  const now = new Date();
  const two = (n: number) => String(n).padStart(2, "0");
  const date = `${now.getFullYear()}-${two(now.getMonth() + 1)}-${
    two(now.getDate())
  }`;
  const path = `${scope.dir}/hand-off/${date.replaceAll("-", "")}-${slug}.md`;

  const items: Item[] = [];
  const failures: Failure[] = [];
  const notes: string[] = [];
  try {
    const file = join(w.root, path);
    let text = await readIfPresent(file);
    if (text === undefined) {
      text = document(slug, date, scope, previous);
      if (await writeNew(file, text) === "kept") {
        throw new Failure(`${path} is there but cannot be read`, "io", 74);
      }
      items.push({ path, result: "created" });
    } else items.push({ path, result: "kept" });
    if (!written(stateRecap(text))) {
      notes.push(
        "STATE.md not linked: write the State Recap, then run this again",
      );
    } else {
      const target = `hand-off/${basename(path)}`;
      if (previous?.target === target) {
        items.push({ path: state, result: "kept" });
      } else {
        await point(join(w.root, state), target);
        items.push({ path: state, result: previous ? "updated" : "created" });
      }
    }
  } catch (err) {
    const f = asFailure(err);
    failures.push(f.code === 70 ? new Failure(f.message, "io", 74) : f);
  }
  return {
    text: lines(items.map((i) => `${i.path}\t${i.result}`)),
    data: { items },
    failures,
    notes,
  };
}
