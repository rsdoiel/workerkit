// workspace.ts finds a workspace, reads its project list and describes projects.
import { dirname, join, relative, SEPARATOR } from "@std/path";
import { badData, noInput } from "./errors.ts";

/** The project list files a workspace may hold, in order of preference. */
export const listFiles = ["Experiments.md", "Projects.md"];

/** Entry is one project as listed.
 *
 * Example:
 *   const e: Entry = { name: "a", section: "Tools", url: null, description: "A." };
 */
export type Entry = {
  name: string;
  section: string;
  url: string | null;
  description: string;
};

/** Workspace is a root directory and its listed projects.
 *
 * Example:
 *   const w: Workspace = { root: "/home/me/lab", entries: [] };
 */
export type Workspace = { root: string; entries: Entry[] };

/** CodeMeta holds the fields of codemeta.json that wk reports.
 *
 * Example:
 *   const c: CodeMeta = { version: "0.0.1", developmentStatus: null, programmingLanguage: [] };
 */
export type CodeMeta = {
  version: string | null;
  developmentStatus: string | null;
  programmingLanguage: string[];
};

const projectName =
  /^(?:\[([A-Za-z0-9][\w.-]*)\]\((\S+)\)|([A-Za-z0-9][\w.-]*))\s*$/;

/** parseList reads the projects from a Markdown definition list. A project is
 * a link or a bare one-word name on its own line, followed by a ": " line.
 * Fenced code is skipped.
 *
 * Parameters:
 *   text (string) — the contents of Experiments.md or Projects.md
 *
 * Returns:
 *   Entry[] — the projects in file order
 *
 * Example:
 *   parseList("# T\n\nalpha\n: First.\n")[0].name; // "alpha"
 */
export function parseList(text: string): Entry[] {
  const lines = text.split(/\r?\n/);
  const entries: Entry[] = [];
  let section = "";
  let fence = "";
  for (let i = 0; i < lines.length; i++) {
    const mark = lines[i].match(/^(```|~~~)/)?.[1];
    if (fence) {
      if (mark === fence) fence = "";
      continue;
    }
    if (mark) {
      fence = mark;
      continue;
    }
    const heading = lines[i].match(/^#{1,6}\s+(.*?)\s*$/);
    if (heading) {
      section = heading[1];
      continue;
    }
    const name = lines[i].match(projectName);
    const definition = lines[i + 1]?.match(/^:\s+(.*?)\s*$/);
    if (name && definition) {
      entries.push({
        name: name[1] ?? name[3],
        section,
        url: name[2] ?? null,
        description: definition[1],
      });
    }
  }
  return entries;
}

/** isDirectory reports whether path is a directory; a missing path is not.
 *
 * Parameters:
 *   path (string) — the path to test
 *
 * Returns:
 *   Promise<boolean>
 *
 * Example:
 *   await isDirectory("/tmp"); // true
 */
export async function isDirectory(path: string): Promise<boolean> {
  try {
    return (await Deno.stat(path)).isDirectory;
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) return false;
    throw err;
  }
}

/** readIfPresent reads a text file; a missing one is undefined.
 *
 * Parameters:
 *   path (string) — the file
 *
 * Returns:
 *   Promise<string | undefined>
 *
 * Example:
 *   await readIfPresent("/no/such/file"); // undefined
 */
export async function readIfPresent(
  path: string,
): Promise<string | undefined> {
  try {
    return await Deno.readTextFile(path);
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) return undefined;
    throw err;
  }
}

/** addEntry puts a project at the end of a section of a project list.
 *
 * Parameters:
 *   text (string) — the contents of the list
 *   section (string) — the text of the heading to put it under
 *   name (string) — the project
 *   description (string) — one line
 *
 * Returns:
 *   string | undefined — the new list, or undefined without such a heading
 *
 * Example:
 *   addEntry("## Tools\n", "Tools", "a", "A."); // "## Tools\n\na\n: A.\n"
 */
export function addEntry(
  text: string,
  section: string,
  name: string,
  description: string,
): string | undefined {
  const eol = text.includes("\r\n") ? "\r\n" : "\n";
  const lines = text.split(/\r?\n/);
  let fence = "";
  let start = -1;
  let end = lines.length;
  for (let i = 0; i < lines.length; i++) {
    const mark = lines[i].match(/^(```|~~~)/)?.[1];
    if (fence) {
      if (mark === fence) fence = "";
      continue;
    }
    if (mark) {
      fence = mark;
      continue;
    }
    const heading = lines[i].match(/^#{1,6}\s+(.*?)\s*$/);
    if (!heading) continue;
    if (start >= 0) {
      end = i;
      break;
    }
    if (heading[1] === section) start = i;
  }
  if (start < 0) return undefined;
  let last = end - 1;
  while (lines[last].trim() === "") last--;
  const rest = lines.slice(end);
  return [
    ...lines.slice(0, last + 1),
    "",
    name,
    `: ${description}`,
    ...(rest.length > 0 ? ["", ...rest] : [""]),
  ].join(eol);
}

/** findWorkspace reads the nearest project list at or above a directory.
 *
 * Parameters:
 *   from (string) — the directory to start in
 *
 * Returns:
 *   Promise<Workspace> — throws a no_input Failure when there is none
 *
 * Example:
 *   const w = await findWorkspace(Deno.cwd());
 */
export async function findWorkspace(from: string): Promise<Workspace> {
  for (let dir = from;; dir = dirname(dir)) {
    for (const file of listFiles) {
      const text = await readIfPresent(join(dir, file));
      if (text !== undefined) return { root: dir, entries: parseList(text) };
    }
    if (dirname(dir) === dir) break;
  }
  throw noInput(`no ${listFiles.join(" or ")} in ${from} or above it`);
}

/** currentProject returns the listed project containing a directory.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   dir (string) — a directory inside it
 *
 * Returns:
 *   Entry | undefined
 *
 * Example:
 *   currentProject(w, join(w.root, "alpha", "sub"))?.name; // "alpha"
 */
export function currentProject(w: Workspace, dir: string): Entry | undefined {
  const first = relative(w.root, dir).split(SEPARATOR)[0];
  return w.entries.find((e) => e.name === first);
}

/** parseCodeMeta reads the reported fields from the text of codemeta.json.
 * programmingLanguage may be a string, an object with a name, or a list.
 *
 * Parameters:
 *   text (string) — the file contents
 *   path (string) — the file name, for the error message
 *
 * Returns:
 *   CodeMeta — throws a data Failure when text is not a JSON object
 *
 * Example:
 *   parseCodeMeta('{"version":"1.0.0"}', "codemeta.json").version; // "1.0.0"
 */
export function parseCodeMeta(text: string, path: string): CodeMeta {
  let doc;
  try {
    doc = JSON.parse(text);
  } catch (err) {
    throw badData(`${path}: ${(err as Error).message.split("\n")[0]}`);
  }
  if (doc === null || typeof doc !== "object" || Array.isArray(doc)) {
    throw badData(`${path}: not a JSON object`);
  }
  const asText = (v: unknown) => typeof v === "string" ? v : null;
  const languages = [doc.programmingLanguage ?? []].flat()
    .map((l) => asText(l) ?? asText(l?.name))
    .filter((l): l is string => l !== null);
  return {
    version: asText(doc.version),
    developmentStatus: asText(doc.developmentStatus),
    programmingLanguage: languages,
  };
}

/** Description is everything project show reports.
 *
 * Example:
 *   const d: Description = await describe(w, w.entries[0]);
 */
export type Description = Entry & {
  directory: string | null;
  codemeta: CodeMeta | null;
  records: string | null;
};

/** describe joins a list entry with what is on disk.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   e (Entry) — the project
 *
 * Returns:
 *   Promise<Description> — paths are relative to the workspace root
 *
 * Example:
 *   (await describe(w, w.entries[0])).records; // "agents/projects/alpha"
 */
export async function describe(w: Workspace, e: Entry): Promise<Description> {
  const dir = join(w.root, e.name);
  const present = await isDirectory(dir);
  const path = join(dir, "codemeta.json");
  const text = present ? await readIfPresent(path) : undefined;
  const records = `agents/projects/${e.name}`;
  return {
    ...e,
    directory: present ? e.name : null,
    codemeta: text === undefined ? null : parseCodeMeta(text, path),
    records: await isDirectory(join(w.root, records)) ? records : null,
  };
}
