// wk.ts is the entry point of the wk command: the command table, option
// parsing and output.
import { join } from "@std/path";
import { releaseCheck } from "./check.ts";
import { codemetaSync } from "./codemeta.ts";
import { projectCreate } from "./create.ts";
import { depsCheck } from "./deps.ts";
import { asFailure, Failure, negative, usage } from "./errors.ts";
import { handoffNew } from "./handoff.ts";
import { topics } from "./help.ts";
import { addEntries, entry, unignored } from "./ignore.ts";
import { releaseOrder } from "./release.ts";
import { exists, Status, status, Target, targets } from "./repos.ts";
import { dash, lines, Result } from "./result.ts";
import { clone, Outcome, pull } from "./sync.ts";
import { licenseText, releaseDate, releaseHash, version } from "./version.ts";
import {
  currentProject,
  describe,
  findWorkspace,
  isDirectory,
  Workspace,
} from "./workspace.ts";

/** Command is one row of the command table. */
type Command = {
  noun: string;
  verb: string;
  maxArgs: number;
  /** The options it accepts besides --help, --version, --license and --json. */
  takes?: string[];
  run: (
    w: Workspace,
    args: string[],
    options: Map<string, string>,
  ) => Promise<Result>;
};

async function projectList(w: Workspace): Promise<Result> {
  const projects = [];
  for (const e of w.entries) {
    const present = await isDirectory(join(w.root, e.name));
    projects.push({ ...e, directory: present ? e.name : null });
  }
  return {
    text: lines(w.entries.map((e) => e.name)),
    data: { projects },
    failures: [],
  };
}

async function projectShow(w: Workspace, args: string[]): Promise<Result> {
  let entry;
  if (args.length > 0) {
    entry = w.entries.find((e) => e.name === args[0]);
    if (!entry) throw negative(`no project named ${args[0]}`);
  } else {
    entry = currentProject(w, await Deno.realPath(Deno.cwd()));
    if (!entry) throw usage("project show needs NAME outside a project");
  }
  const d = await describe(w, entry);
  const fields = [
    ["name", d.name],
    ["section", d.section],
    ["url", d.url],
    ["directory", d.directory],
    ["version", d.codemeta?.version],
    ["status", d.codemeta?.developmentStatus],
    ["languages", d.codemeta?.programmingLanguage.join(", ")],
    ["records", d.records],
    ["description", d.description],
  ] as const;
  return {
    text: lines(fields.map(([k, v]) => `${k}: ${dash(v)}`)),
    data: d,
    failures: [],
  };
}

async function repoStatus(w: Workspace, args: string[]): Promise<Result> {
  const failures: Failure[] = [];
  let wanted = await targets(w, (err) => failures.push(asFailure(err)));
  if (args.length > 0) {
    wanted = wanted.filter((t) => t.name === args[0]);
    if (wanted.length === 0) throw negative(`no repository named ${args[0]}`);
  }
  const repositories: Status[] = [];
  for (const t of wanted) {
    try {
      repositories.push(await status(t));
    } catch (err) {
      const f = asFailure(err);
      failures.push(new Failure(`${t.name}: ${f.message}`, f.kind, f.code));
    }
  }
  return {
    text: lines(
      repositories.map((r) =>
        [r.name, r.state, r.branch, r.ahead, r.behind, r.kind].map(dash)
          .join("\t")
      ),
    ),
    data: { repositories },
    failures,
  };
}

/** each runs an action on every item, keeping going past failures, and
 * collects the results. Quiet results are listed only when asked by name. */
async function each<T extends { name: string }>(
  items: T[],
  named: boolean,
  quiet: string,
  act: (item: T) => Promise<Outcome>,
): Promise<Result> {
  const failures: Failure[] = [];
  const repositories: { name: string; result: string }[] = [];
  const counts: Record<string, number> = {};
  for (const item of items) {
    let outcome: Outcome;
    try {
      outcome = await act(item);
    } catch (err) {
      outcome = { result: "failed", failure: asFailure(err) };
    }
    const { result, failure: f } = outcome;
    counts[result] = (counts[result] ?? 0) + 1;
    if (named || result !== quiet) {
      repositories.push({ name: item.name, result });
    }
    if (f) {
      failures.push(new Failure(`${item.name}: ${f.message}`, f.kind, f.code));
    }
  }
  return {
    text: lines(repositories.map((r) => `${r.name}\t${r.result}`)),
    data: { repositories, counts },
    failures,
    notes: [Object.entries(counts).map(([k, n]) => `${k} ${n}`).join(", ")],
  };
}

const unique = <T>(items: T[]) => [...new Set(items)];

async function repoClone(w: Workspace, args: string[]): Promise<Result> {
  const listed = new Map(w.entries.map((e) => [e.name, e]));
  const names = args.length > 0 ? unique(args) : [...listed.keys()];
  const wanted = names.map((name) => {
    const entry = listed.get(name);
    if (!entry) throw negative(`no project named ${name}`);
    return entry;
  });
  const named = args.length > 0;
  return await each(wanted, named, "present", (e) => clone(w, e, named));
}

const isClone = async (t: Target) =>
  await isDirectory(t.path) && await exists(join(t.path, ".git"));

async function repoPull(w: Workspace, args: string[]): Promise<Result> {
  // A directory that cannot be searched only matters if it hides a name,
  // which is then reported as unknown.
  const all = await targets(w, () => {});
  const wanted: Target[] = [];
  if (args.length === 0) {
    for (const t of all) {
      if (t.kind === "project" && await isClone(t)) wanted.push(t);
    }
  } else {
    for (const name of unique(args)) {
      const t = all.find((t) => t.name === name);
      if (!t) throw negative(`no repository named ${name}`);
      if (!await isClone(t)) throw negative(`${name} is not a clone`);
      wanted.push(t);
    }
  }
  return await each(wanted, args.length > 0, "current", pull);
}

async function repoIgnore(
  w: Workspace,
  _args: string[],
  options: Map<string, string>,
): Promise<Result> {
  const write = options.has("write");
  const failures: Failure[] = [];
  const found = await unignored(w.root, (err) => failures.push(asFailure(err)));
  let written = false;
  const added: string[] = [];
  if (write) {
    const entries: string[] = [];
    for (const f of found) {
      try {
        entries.push(entry(f.path));
        added.push(f.path);
      } catch (err) {
        failures.push(asFailure(err));
      }
    }
    try {
      await addEntries(w.root, entries);
      written = entries.length > 0;
    } catch (err) {
      failures.push(asFailure(err));
      added.length = 0;
    }
  }
  return {
    text: lines(found.map((f) => f.path)),
    data: { directories: found, written },
    failures,
    notes: [write ? `${added.length} added` : `${found.length} not ignored`],
    status: !write && found.length > 0 ? 1 : 0,
  };
}

/** The command table: usage checks and dispatch come from it. */
const commands: Command[] = [
  { noun: "project", verb: "list", maxArgs: 0, run: projectList },
  { noun: "project", verb: "show", maxArgs: 1, run: projectShow },
  {
    noun: "project",
    verb: "create",
    maxArgs: 3,
    takes: ["description", "section"],
    run: projectCreate,
  },
  { noun: "repo", verb: "status", maxArgs: 1, run: repoStatus },
  { noun: "repo", verb: "clone", maxArgs: Infinity, run: repoClone },
  { noun: "repo", verb: "pull", maxArgs: Infinity, run: repoPull },
  {
    noun: "repo",
    verb: "ignore",
    maxArgs: 0,
    takes: ["write"],
    run: repoIgnore,
  },
  { noun: "deps", verb: "check", maxArgs: Infinity, run: depsCheck },
  { noun: "release", verb: "order", maxArgs: 0, run: releaseOrder },
  { noun: "release", verb: "check", maxArgs: 1, run: releaseCheck },
  { noun: "handoff", verb: "new", maxArgs: 2, run: handoffNew },
  {
    noun: "codemeta",
    verb: "sync",
    maxArgs: Infinity,
    takes: ["write"],
    run: (w, args, options) => codemetaSync(w, args, options.has("write")),
  },
];

const longOptions = ["help", "version", "license", "json", "write"];
/** Long options followed by a value, as the next word or after "=". */
const valueOptions = ["description", "section"];

/** parseArgs separates options, which may appear anywhere, from words.
 *
 * Parameters:
 *   args (string[]) — the command-line arguments
 *
 * Returns:
 *   object — the options by long name, with their values ("" for those that
 *   take none), and the other words; throws a usage Failure on an unknown
 *   option or a missing value
 *
 * Example:
 *   parseArgs(["repo", "-j", "status"]).options.has("json"); // true
 */
export function parseArgs(args: string[]) {
  const options = new Map<string, string>();
  const words: string[] = [];
  const add = (given: string, found: string | undefined) => {
    if (!found) throw usage(`unknown option ${given}`);
    options.set(found, "");
  };
  for (let i = 0; i < args.length; i++) {
    const a = args[i];
    if (a.startsWith("--")) {
      const [, name, value] = a.match(/^--([^=]*)(?:=([\s\S]*))?$/)!;
      if (valueOptions.includes(name)) {
        const v = value ?? args[++i];
        if (v === undefined) throw usage(`--${name} needs a value`);
        options.set(name, v);
      } else add(a, longOptions.find((o) => a === `--${o}`));
    } else if (a.startsWith("-") && a.length > 1) {
      for (const c of a.slice(1)) {
        add(`-${c}`, longOptions.find((o) => o[0] === c));
      }
    } else words.push(a);
  }
  return { options, words };
}

function help(topic: string): number {
  const text = topics.get(topic);
  if (text === undefined) throw usage(`no help topic ${topic}`);
  console.log(text);
  return 0;
}

async function dispatch(
  options: Map<string, string>,
  words: string[],
): Promise<number> {
  const [noun, verb, ...args] = words;
  if (options.has("help")) return help(topics.has(noun) ? noun : "");
  if (options.has("version")) {
    console.log(`wk ${version} ${releaseDate} ${releaseHash}`.trimEnd());
    return 0;
  }
  if (options.has("license")) {
    console.log(licenseText);
    return 0;
  }
  if (noun === undefined) throw usage("expected a command; see wk help");
  if (noun === "help") {
    if (words.length > 2) throw usage("help takes at most one TOPIC");
    return help(verb ?? "");
  }
  if (!commands.some((c) => c.noun === noun)) {
    throw usage(`unknown command ${noun}`);
  }
  if (verb === undefined) {
    throw usage(`${noun} needs a verb; see wk help ${noun}`);
  }
  const command = commands.find((c) => c.noun === noun && c.verb === verb);
  if (!command) throw usage(`unknown command ${noun} ${verb}`);
  if (args.length > command.maxArgs) {
    throw usage(`too many arguments for ${noun} ${verb}`);
  }
  for (const name of options.keys()) {
    if (name !== "json" && !command.takes?.includes(name)) {
      throw usage(`--${name} does not apply to ${noun} ${verb}`);
    }
  }
  const w = await findWorkspace(await Deno.realPath(Deno.cwd()));
  const result = await command.run(w, args, options);
  const errors = result.failures.map(errorObject);
  if (options.has("json")) {
    const data = errors.length ? { ...result.data, errors } : result.data;
    console.log(JSON.stringify(data, null, 2));
  } else {
    await Deno.stdout.write(new TextEncoder().encode(result.text));
  }
  for (const f of result.failures) console.error(`wk: ${f.message}`);
  for (const note of result.notes ?? []) {
    if (note) console.error(`wk: ${note}`);
  }
  return result.failures[0]?.code ?? result.status ?? 0;
}

const errorObject = (f: Failure) => ({
  error: f.message,
  class: f.kind,
  code: f.code,
});

/** run executes one command line and returns the exit code.
 *
 * Parameters:
 *   args (string[]) — the command-line arguments, without the program name
 *
 * Returns:
 *   Promise<number> — see EXIT STATUS in the help
 *
 * Example:
 *   const code = await run(["project", "list"]);
 */
export async function run(args: string[]): Promise<number> {
  let json = false;
  try {
    const { options, words } = parseArgs(args);
    json = options.has("json");
    return await dispatch(options, words);
  } catch (err) {
    const f = asFailure(err);
    if (json) console.log(JSON.stringify(errorObject(f)));
    console.error(`wk: ${f.message}`);
    return f.code;
  }
}

if (import.meta.main) Deno.exit(await run(Deno.args));
