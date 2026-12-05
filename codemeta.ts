// codemeta.ts is wk codemeta sync: it keeps the softwareRequirements of a Go
// project's codemeta.json in step with its go.mod, rewriting only the members
// that differ.
import { join } from "@std/path";
import { loadConfig } from "./config.ts";
import { asFailure, badData, Failure, noInput } from "./errors.ts";
import { replaceFile } from "./files.ts";
import { goDirective, parseGoMod } from "./gomod.ts";
import { findModules, Module, selectProjects } from "./modules.ts";
import { exists } from "./repos.ts";
import { dash, lines, Result } from "./result.ts";
import { Workspace } from "./workspace.ts";

/** Change is one difference between go.mod and codemeta.json.
 *
 * Example:
 *   const c: Change = { field: "softwareRequirements", kind: "add",
 *     name: "github.com/me/fdx", to: "github.com/me/fdx >= 1.0.6" };
 */
export type Change = {
  field: "softwareRequirements" | "programmingLanguage";
  kind: "add" | "update";
  name: string;
  from?: string;
  to: string;
};

/** SyncResult is what syncCodemeta found.
 *
 * Example:
 *   const r: SyncResult = { changes: [], warnings: [], updates: {} };
 */
export type SyncResult = {
  changes: Change[];
  warnings: string[];
  /** updates holds the new value of each codemeta member that changed. */
  updates: Record<string, unknown>;
};

const versionAt = /^(\s*>=\s*)v?(\d[\w.+-]*)/;

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** rewrite returns an entry for name brought to version, the entry itself when
 * it already agrees, null when it is about name but has no version that can be
 * changed safely, or undefined when the entry is about something else.
 *
 * An entry is about name when it starts with it, or, for a module path, when
 * it names the path in parentheses, as in "kb (github.com/x/y) >= 1.0.0". */
function rewrite(
  entry: string,
  name: string,
  ver: string,
): string | null | undefined {
  const quoted = escapeRegExp(name);
  if (new RegExp(`^${quoted}(?=\\s|>|$)`).test(entry)) {
    const rest = entry.slice(name.length);
    const m = rest.match(versionAt);
    if (m) {
      return m[2] === ver
        ? entry
        : `${name} >= ${ver}${rest.slice(m[0].length)}`;
    }
    return /^\s*(\(|$)/.test(rest)
      ? `${name} >= ${ver}${rest.trimEnd()}`
      : null;
  }
  const named = name.includes("/")
    ? entry.match(new RegExp(`\\(\\s*${quoted}\\s*\\)`))
    : null;
  if (!named) return undefined;
  const head = entry.slice(0, named.index! + named[0].length);
  const rest = entry.slice(head.length);
  const m = rest.match(/(>=\s*v?)(\d[\w.+-]*)/);
  if (!m) return null;
  const at = m.index! + m[1].length;
  return head + rest.slice(0, at) + ver + rest.slice(at + m[2].length);
}

/** namedModule returns the module path an entry names under prefix. */
function namedModule(entry: string, prefix: string): string | undefined {
  const quoted = escapeRegExp(prefix);
  const m = entry.match(new RegExp(`^(${quoted}[\\w./~-]+)`)) ??
    entry.match(new RegExp(`\\(\\s*(${quoted}[\\w./~-]+)\\s*\\)`));
  return m?.[1];
}

/** syncCodemeta compares a codemeta object with a go.mod file. The Go version
 * and each direct requirement under prefix belong in softwareRequirements and
 * are updated or added. An indirect requirement is updated when it is already
 * listed and never added. Nothing is removed. A "Go >= x" entry in
 * programmingLanguage is updated too.
 *
 * Parameters:
 *   meta (Record<string, unknown>) — the parsed codemeta.json, not modified
 *   goModText (string) — the contents of go.mod
 *   prefix (string) — module prefix of the author's modules, ending in "/"
 *
 * Returns:
 *   SyncResult — the changes, warnings, and new values of changed members
 *
 * Throws:
 *   Error — when softwareRequirements is present and is not a list
 *
 * Example:
 *   const r = syncCodemeta({ softwareRequirements: [] },
 *     "module github.com/me/a\ngo 1.27.4\n", "github.com/me/");
 *   // r.updates.softwareRequirements => ["Go >= 1.27.4"]
 */
export function syncCodemeta(
  meta: Record<string, unknown>,
  goModText: string,
  prefix: string,
): SyncResult {
  const listed = meta.softwareRequirements ?? [];
  if (!Array.isArray(listed)) {
    throw new Error("softwareRequirements is not a list");
  }
  const list: unknown[] = [...listed];
  const result: SyncResult = { changes: [], warnings: [], updates: {} };
  const mod = parseGoMod(goModText);
  const goVersion = goDirective(goModText);

  type Want = { name: string; version: string; add: boolean };
  const wants: Want[] = [];
  if (goVersion) wants.push({ name: "Go", version: goVersion, add: true });
  for (const r of mod.requires) {
    if (!r.path.startsWith(prefix)) continue;
    if (mod.replaced.includes(r.path)) {
      result.warnings.push(`${r.path} is replaced in go.mod, not checked`);
      continue;
    }
    wants.push({
      name: r.path,
      version: r.version.replace(/^v/, "").replace(/\+incompatible$/, ""),
      add: !r.indirect,
    });
  }

  // Update what is listed, in the order it is listed.
  const found = new Set<string>();
  for (let i = 0; i < list.length; i++) {
    const entry = list[i];
    if (typeof entry !== "string") continue;
    for (const w of wants) {
      const next = rewrite(entry, w.name, w.version);
      if (next === undefined) continue;
      found.add(w.name);
      if (next === null) {
        result.warnings.push(
          `cannot set the version of "${entry}" (go.mod has ${w.version})`,
        );
      } else if (next !== entry) {
        list[i] = next;
        result.changes.push({
          field: "softwareRequirements",
          kind: "update",
          name: w.name,
          from: entry,
          to: next,
        });
      }
      break;
    }
    const path = namedModule(entry, prefix);
    if (path && !mod.requires.some((r) => r.path === path)) {
      result.warnings.push(
        `"${entry}" is listed but go.mod does not require it`,
      );
    }
  }

  // Add what is missing: Go first, modules after the last of the author's.
  for (const w of wants) {
    if (!w.add || found.has(w.name)) continue;
    const to = `${w.name} >= ${w.version}`;
    if (w.name === "Go") {
      list.unshift(to);
    } else {
      let at = list.findLastIndex((e) =>
        typeof e === "string" &&
        (namedModule(e, prefix) !== undefined || /^Go(\s|>|$)/.test(e))
      );
      at = at < 0 ? list.length : at + 1;
      list.splice(at, 0, to);
    }
    result.changes.push({
      field: "softwareRequirements",
      kind: "add",
      name: w.name,
      to,
    });
  }
  if (result.changes.length > 0) result.updates.softwareRequirements = list;

  // programmingLanguage: only a Go entry that already states a version.
  const lang = meta.programmingLanguage;
  if (goVersion && (typeof lang === "string" || Array.isArray(lang))) {
    const before = result.changes.length;
    const bump = (e: unknown) => {
      if (typeof e !== "string" || !/^Go\s*>=/.test(e)) return e;
      const next = rewrite(e, "Go", goVersion);
      if (typeof next !== "string" || next === e) return e;
      result.changes.push({
        field: "programmingLanguage",
        kind: "update",
        name: "Go",
        from: e,
        to: next,
      });
      return next;
    };
    const next = Array.isArray(lang) ? lang.map(bump) : bump(lang);
    if (result.changes.length > before) {
      result.updates.programmingLanguage = next;
    }
  }
  return result;
}

/** skipString returns the index just past the JSON string starting at i. */
function skipString(text: string, i: number): number {
  for (i++; text[i] !== '"'; i++) {
    if (text[i] === "\\") i++;
  }
  return i + 1;
}

/** memberSpan finds the value of a top-level member of a valid JSON object. */
function memberSpan(text: string, key: string): [number, number] | undefined {
  let depth = 0;
  let start = -1;
  let span: [number, number] | undefined;
  const close = (end: number) => {
    span = [start, start + text.slice(start, end).trimEnd().length];
    start = -1;
  };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === '"') {
      const end = skipString(text, i);
      const colon = text.slice(end).match(/^\s*:\s*/);
      if (depth === 1 && colon && JSON.parse(text.slice(i, end)) === key) {
        start = end + colon[0].length;
        i = start - 1;
      } else {
        i = end - 1;
      }
    } else if (c === "{" || c === "[") {
      depth++;
    } else if (c === "}" || c === "]") {
      if (depth === 1 && start >= 0) close(i);
      depth--;
    } else if (c === "," && depth === 1 && start >= 0) {
      close(i);
    }
  }
  // As JSON.parse does, the last of repeated members wins.
  return span;
}

/** replaceMember sets one top-level member in the text of a JSON object,
 * leaving every other byte alone. A missing member is appended. The new value
 * is indented two spaces per level, as cmt writes codemeta.json.
 *
 * Parameters:
 *   text (string) — a valid JSON object
 *   key (string) — the member name
 *   value (unknown) — its new value
 *
 * Returns:
 *   string — the new text
 *
 * Example:
 *   replaceMember('{\n  "a": 1\n}\n', "a", 2); // '{\n  "a": 2\n}\n'
 */
export function replaceMember(
  text: string,
  key: string,
  value: unknown,
): string {
  const eol = text.includes("\r\n") ? "\r\n" : "\n";
  const json = JSON.stringify(value, null, 2).replaceAll("\n", eol + "  ");
  const span = memberSpan(text, key);
  if (span) return text.slice(0, span[0]) + json + text.slice(span[1]);
  const end = text.lastIndexOf("}");
  const head = text.slice(0, end).trimEnd();
  const comma = head.endsWith("{") ? "" : ",";
  return `${head}${comma}${eol}  ${JSON.stringify(key)}: ${json}${eol}${
    text.slice(end)
  }`;
}

/** The files cmt generates from codemeta.json. */
const generated = ["version.go", "version.ts", "about.md", "CITATION.cff"];

type Report = {
  dir: string;
  module: string;
  changes: Change[];
  written: boolean;
};

async function readMeta(path: string, shown: string) {
  try {
    return await Deno.readTextFile(path);
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) {
      throw noInput(`${shown}: not found`);
    }
    throw err;
  }
}

async function syncModule(
  w: Workspace,
  m: Module,
  prefix: string,
  write: boolean,
  notes: string[],
): Promise<Report> {
  const shown = `${m.dir}/codemeta.json`;
  const path = join(w.root, shown);
  let text = await readMeta(path, shown);
  let result: SyncResult;
  try {
    const meta = JSON.parse(text);
    if (typeof meta !== "object" || meta === null || Array.isArray(meta)) {
      throw new Error("not a JSON object");
    }
    result = syncCodemeta(meta, m.text, prefix);
  } catch (err) {
    throw badData(`${shown}: ${(err as Error).message.split("\n")[0]}`);
  }
  for (const warning of result.warnings) {
    notes.push(`warning: ${m.dir}: ${warning}`);
  }
  const report = {
    dir: m.dir,
    module: m.mod.module,
    changes: result.changes,
    written: false,
  };
  if (!write || result.changes.length === 0) return report;
  for (const [key, value] of Object.entries(result.updates)) {
    text = replaceMember(text, key, value);
  }
  try {
    await replaceFile(path, text);
  } catch (err) {
    if (err instanceof Deno.errors.PermissionDenied) throw err;
    throw new Failure(`${shown}: ${(err as Error).message}`, "io", 74);
  }
  report.written = true;
  const present: string[] = [];
  for (const name of generated) {
    if (await exists(join(w.root, m.dir, name))) present.push(name);
  }
  if (present.length > 0) {
    notes.push(`next: cd ${m.dir} && cmt codemeta.json ${present.join(" ")}`);
  }
  return report;
}

/** codemetaSync runs wk codemeta sync.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   names (string[]) — projects to check; none means every cloned project
 *   write (boolean) — whether to update codemeta.json
 *
 * Returns:
 *   Promise<Result> — status 1 when something is out of step and not written.
 *   A missing codemeta.json fails only at the root of a project asked for by
 *   name, and is otherwise a warning.
 *
 * Example:
 *   (await codemetaSync(w, ["alpha"], false)).status;
 */
export async function codemetaSync(
  w: Workspace,
  names: string[],
  write: boolean,
): Promise<Result> {
  const { modulePrefix: prefix } = await loadConfig(w.root);
  const projects = await selectProjects(w, names);
  const failures: Failure[] = [];
  const notes: string[] = [];
  const reports: Report[] = [];
  for (const m of await findModules(w, projects, prefix, failures)) {
    const required = names.length > 0 && m.dir === m.project;
    try {
      if (!required && !await exists(join(w.root, m.dir, "codemeta.json"))) {
        notes.push(`warning: ${m.dir}: no codemeta.json`);
        continue;
      }
      reports.push(await syncModule(w, m, prefix, write, notes));
    } catch (err) {
      failures.push(asFailure(err));
    }
  }
  const changes = reports.reduce((n, r) => n + r.changes.length, 0);
  const written = reports.filter((r) => r.written).length;
  const rows = reports.flatMap((r) =>
    r.changes.map((c) =>
      [r.dir, c.kind, c.field, dash(c.from), c.to].join("\t")
    )
  );
  return {
    text: lines(rows),
    data: {
      modules: reports,
      counts: { modules: reports.length, changes, written },
    },
    failures,
    notes: [
      ...notes,
      `${reports.length} modules, ${changes} differences, ${written} files written`,
    ],
    status: !write && changes > 0 ? 1 : 0,
  };
}
