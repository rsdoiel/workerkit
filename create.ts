// create.ts is wk project create: it sets up a new project, or adopts a
// directory, in the workspace. It never overwrites a file, so running it again
// finishes what is missing. Everything that can be checked is checked before
// anything is written.
import { join } from "@std/path";
import { loadProjectConfig, ProjectConfig } from "./config.ts";
import { asFailure, badData, Failure, negative, usage } from "./errors.ts";
import { replaceFile, writeNew } from "./files.ts";
import { parseGoMod } from "./gomod.ts";
import { addEntries, entry, ignored } from "./ignore.ts";
import { exists, git } from "./repos.ts";
import { planProgram, Program, rootPackages } from "./program.ts";
import { lines, Result } from "./result.ts";
import {
  addEntry,
  isDirectory,
  listFiles,
  parseCodeMeta,
  readIfPresent,
  Workspace,
} from "./workspace.ts";

/** Go's keywords, none of which can name a package. */
const keywords = new Set(
  ("break case chan const continue default defer else fallthrough for func go " +
    "goto if import interface map package range return select struct switch " +
    "type var").split(" "),
);
const recordsIndex = "agents/projects/index.md";
const indexHeader = "| Project | Description | Overview | Also holds |\n" +
  "|---|---|---|---|";

const unavailable = (m: string) => new Failure(m, "unavailable", 69);
const cantCreate = (m: string) => new Failure(m, "cant_create", 73);

/** Item is one thing project create saw to, and what it did.
 *
 * Example:
 *   const i: Item = { path: "frob/LICENSE", result: "created" };
 */
export type Item = { path: string; result: "created" | "updated" | "kept" };

/** checkName refuses a name that cannot be a Go project of the workspace.
 *
 * Parameters:
 *   name (string) — the proposed project name
 *
 * Returns:
 *   void — throws a usage Failure
 *
 * Example:
 *   checkName("frob");
 */
export function checkName(name: string): void {
  if (
    !/^[a-z][a-z0-9_]*$/.test(name) || keywords.has(name) ||
    name === "main" || name === "workspace"
  ) {
    throw usage(
      `bad project name ${name}: use lowercase letters, digits and _, ` +
        "starting with a letter; not a Go keyword, main or workspace",
    );
  }
}

/** addRow puts a project's row in the records index, in order of name.
 *
 * Parameters:
 *   text (string) — the contents of the index
 *   name (string) — the project
 *   row (string) — its table row
 *
 * Returns:
 *   string | undefined — the new index, or undefined when the row is there
 *
 * Example:
 *   addRow("", "a", "| [a](a/) | A. | — | notes |");
 */
export function addRow(
  text: string,
  name: string,
  row: string,
): string | undefined {
  if (text.includes(`| [${name}](`)) return undefined;
  const all = text.split("\n");
  const header = all.findIndex((l, i) =>
    l.startsWith("|") && /^\|[\s|:-]+\|\s*$/.test(all[i + 1] ?? "")
  );
  if (header < 0) {
    const gap = text === "" || text.endsWith("\n\n") ? "" : "\n";
    return `${text}${gap}${indexHeader}\n${row}\n`;
  }
  let at = header + 2;
  while (all[at]?.startsWith("|")) {
    const other = all[at].match(/^\|\s*\[([^\]]+)\]/)?.[1];
    if (other && other.toLowerCase() > name) break;
    at++;
  }
  all.splice(at, 0, row);
  return all.join("\n");
}

/** template reads a file of templates/ and fills in its placeholders. */
async function template(
  file: string,
  values: Record<string, string>,
): Promise<string> {
  const text = await Deno.readTextFile(
    new URL(`templates/${file}.tmpl`, import.meta.url),
  );
  return text.replace(/\{(\w+)\}/g, (all, key) => values[key] ?? all);
}

/** tool runs one of the programs project create depends on. */
async function tool(dir: string, program: string, args: string[]) {
  try {
    const out = await new Deno.Command(program, {
      args,
      cwd: dir,
      stdin: "null",
    }).output();
    const decode = (b: Uint8Array) => new TextDecoder().decode(b);
    const last = decode(out.stderr).trim().split("\n").at(-1)!;
    return {
      code: out.code,
      stdout: decode(out.stdout),
      // Callers put the program's name in front.
      reason: (last.startsWith(`${program}: `)
        ? last.slice(program.length + 2)
        : last) || `exit ${out.code}`,
    };
  } catch (err) {
    if (
      err instanceof Deno.errors.NotFound ||
      err instanceof Deno.errors.NotCapable
    ) {
      throw unavailable(`${program} was not found`);
    }
    throw err;
  }
}

type Meta = { description?: string; languages: string[] };

async function readMeta(root: string, name: string): Promise<Meta> {
  const shown = `${name}/codemeta.json`;
  const text = await readIfPresent(join(root, shown));
  if (text === undefined) return { languages: [] };
  const meta = parseCodeMeta(text, shown);
  const description = JSON.parse(text).description;
  return {
    description: typeof description === "string"
      ? description.replace(/\s+/g, " ").trim()
      : undefined,
    languages: meta.programmingLanguage,
  };
}

/** Plan is what has been checked and decided before writing. */
type Plan = {
  w: Workspace;
  name: string;
  description: string;
  config: ProjectConfig;
  goVersion: string;
  /** The project list's new contents, or undefined when already listed. */
  list: { file: string; text?: string };
  /** The module path: that of an existing go.mod, else the one to write. */
  module: string;
  /** Present for the cli kind. */
  program?: Program;
  /** Whether the knowledge base already has the project. */
  known: boolean;
};

/** checkSource refuses Go sources that the files to be written would not fit,
 * and plans the program of the cli kind. */
async function checkSource(
  dir: string,
  name: string,
  kind: string,
  prefix: string,
): Promise<Pick<Plan, "module" | "program">> {
  const packages = await rootPackages(dir);
  const cli = kind === "cli";
  if (cli && packages.includes("main")) {
    throw negative(
      `${name}: its root is package main, which cannot be imported`,
    );
  }
  // cmt names version.go, and wk names NAME.go, after the project.
  const other = packages.find((p) => p !== name);
  if (
    other !== undefined &&
    (!await exists(join(dir, "version.go")) ||
      !await hasSource(dir, name) && !await exists(join(dir, `${name}.go`)))
  ) {
    throw negative(`${name}: its root is package ${other}, not ${name}`);
  }
  const goMod = await readIfPresent(join(dir, "go.mod"));
  const module = goMod === undefined ? prefix + name : parseGoMod(goMod).module;
  if (!cli) return { module };
  if (module === "") throw badData(`${name}/go.mod: no module line`);
  return { module, program: await planProgram(dir, name) };
}

async function check(
  w: Workspace,
  args: string[],
  options: Map<string, string>,
): Promise<Plan> {
  if (args.length !== 3) throw usage("project create needs NAME go module|cli");
  const [name, language, kind] = args;
  checkName(name);
  if (language !== "go") throw usage(`unknown language ${language}`);
  if (kind !== "module" && kind !== "cli") throw usage(`unknown kind ${kind}`);
  const given = options.get("description");
  if (given !== undefined && (/[\r\n]/.test(given) || given.trim() === "")) {
    throw usage("--description takes one line of text");
  }
  const config = await loadProjectConfig(w.root);

  const dir = join(w.root, name);
  if (await exists(dir) && !await isDirectory(dir)) {
    throw cantCreate(`${name} exists and is not a directory`);
  }
  const meta = await readMeta(w.root, name);
  if (
    meta.languages.length > 0 &&
    !meta.languages.some((l) => /^go\b/i.test(l))
  ) {
    throw negative(`${name} is a ${meta.languages.join(", ")} project`);
  }
  const description = given?.trim() ?? meta.description;
  if (!description) throw usage("--description is needed");

  const source = await checkSource(dir, name, kind, config.modulePrefix);

  let file = "";
  for (const candidate of listFiles) {
    if (await exists(join(w.root, candidate))) {
      file = candidate;
      break;
    }
  }
  const list: Plan["list"] = { file };
  if (!w.entries.some((e) => e.name === name)) {
    const asked = options.get("section");
    const section = asked ?? config.section;
    if (section === undefined) {
      throw new Failure('wk.json: it needs "section"', "config", 78);
    }
    list.text = addEntry(
      await Deno.readTextFile(join(w.root, file)),
      section,
      name,
      description,
    );
    if (list.text === undefined) {
      const message = `${file} has no section ${section}`;
      throw asked === undefined
        ? new Failure(`wk.json: ${message}`, "config", 78)
        : usage(message);
    }
  }

  let goVersion = "";
  for (
    const [program, flag] of [
      ["git", "--version"],
      ["go", "version"],
      ["cmt", "--version"],
      ["kb", "--version"],
    ]
  ) {
    const out = await tool(w.root, program, [flag]);
    if (out.code !== 0) throw unavailable(`${program}: ${out.reason}`);
  }
  const asked = await tool(w.root, "go", ["env", "GOVERSION"]);
  goVersion = asked.stdout.match(/^go(\d[\w.]*)/)?.[1] ?? "";
  if (goVersion === "") throw unavailable(`go: ${asked.reason}`);
  // Reading the project also shows that there is a knowledge base to add to.
  const shown = await tool(w.root, "kb", ["project", "show", name]);
  if (shown.code > 1) throw unavailable(`kb: ${shown.reason}`);
  const known = shown.code === 0;
  return { w, name, description, config, goVersion, list, known, ...source };
}

function today(): string {
  const now = new Date();
  const two = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${
    two(now.getDate())
  }`;
}

function codemeta(p: Plan, repository: string): string {
  const language = [`Go >= ${p.goVersion}`];
  return JSON.stringify(
    {
      "@context": "https://w3id.org/codemeta/3.0",
      type: "SoftwareSourceCode",
      name: p.name,
      description: p.description,
      codeRepository: repository,
      issueTracker: `${repository}/issues`,
      author: p.config.author,
      license: p.config.license,
      copyrightHolder: p.config.copyrightHolder,
      copyrightYear: new Date().getFullYear(),
      dateCreated: today(),
      dateModified: today(),
      version: "0.0.0",
      developmentStatus: "concept",
      programmingLanguage: language,
      softwareRequirements: language,
    },
    null,
    2,
  ) + "\n";
}

/** hasSource reports whether a directory already holds Go source of its own. */
async function hasSource(dir: string, name: string): Promise<boolean> {
  const ours = new Set(["version.go", `${name}.go`, `${name}_test.go`]);
  for await (const e of Deno.readDir(dir)) {
    if (e.name.endsWith(".go") && !ours.has(e.name)) return true;
  }
  return false;
}

/** apply carries out a plan, adding to items as each step is done. */
async function apply(p: Plan, items: Item[]): Promise<void> {
  const { w, name, description } = p;
  const dir = join(w.root, name);
  const repository = `https://${p.config.modulePrefix}${name}`;
  const build = p.program?.add ? `\ngo build -o bin/${name} ./cmd/${name}` : "";
  const values = { name, description, repository, build };
  const done = (path: string, result: Item["result"]) =>
    items.push({ path, result });
  const file = async (path: string, text: string) =>
    done(path, await writeNew(join(w.root, path), text));

  const had = await isDirectory(dir);
  if (!had) {
    try {
      await Deno.mkdir(dir);
    } catch (err) {
      if (err instanceof Deno.errors.PermissionDenied) throw err;
      throw cantCreate(`${name}: ${(err as Error).message}`);
    }
  }
  done(`${name}/`, had ? "kept" : "created");
  if (await exists(join(dir, ".git"))) done(`${name}/.git`, "kept");
  else {
    const out = await git(w.root, ["init", "-q", "-b", "main", name]);
    if (!out.success) throw cantCreate(`${name}: ${out.reason}`);
    done(`${name}/.git`, "created");
  }
  if (await exists(join(w.root, ".git"))) {
    if ((await ignored(w.root, [name])).has(name)) done(".gitignore", "kept");
    else {
      await addEntries(w.root, [entry(name)]);
      done(".gitignore", "updated");
    }
  }

  await file(`${name}/codemeta.json`, codemeta(p, repository));
  await file(`${name}/LICENSE`, p.config.licenseText);
  await file(`${name}/README.md`, await template("README.md", values));
  await file(`${name}/.gitignore`, await template("gitignore", values));
  const goMod = `module ${p.module}\n\ngo ${p.goVersion}\n`;
  await file(`${name}/go.mod`, goMod);
  // A directory with sources of its own is not given a second package.
  const adopted = await hasSource(dir, name);
  for (const source of ["module.go", "module_test.go"]) {
    const path = `${name}/${source.replace("module", name)}`;
    if (adopted && !await exists(join(w.root, path))) continue;
    await file(path, await template(source, values));
  }
  if (p.program?.add) {
    const quoted = JSON.stringify(description);
    const program = { name, summary: description, quoted, module: p.module };
    // main.go comes last: with it and no cli.go, a program is another's.
    for (
      const [path, source] of [
        ["internal/cli/cli.go", "cli.go"],
        ["internal/cli/cli_test.go", "cli_test.go"],
        [`cmd/${name}/main.go`, "main.go"],
      ]
    ) {
      await file(`${name}/${path}`, await template(source, program));
    }
  } else if (p.program?.keptMain) done(`${name}/cmd/${name}/main.go`, "kept");

  const derived = ["version.go", "CITATION.cff"];
  const missing: string[] = [];
  for (const f of derived) {
    if (!await exists(join(dir, f))) missing.push(f);
  }
  if (missing.length > 0) {
    const out = await tool(dir, "cmt", ["codemeta.json", ...missing]);
    if (out.code !== 0) {
      // What a failed cmt wrote may be cut short, and a rerun would keep it.
      for (const f of missing) {
        await Deno.remove(join(dir, f)).catch((err) => {
          if (!(err instanceof Deno.errors.NotFound)) throw err;
        });
      }
      throw unavailable(`cmt: ${out.reason}`);
    }
    for (const f of missing) {
      if (!await exists(join(dir, f))) throw unavailable(`cmt: wrote no ${f}`);
    }
  }
  for (const f of derived) {
    done(`${name}/${f}`, missing.includes(f) ? "created" : "kept");
  }

  if (p.known) done(`kb:${name}`, "kept");
  else {
    const added = await tool(w.root, "kb", [
      "project",
      "add",
      "--status",
      "concept",
      "--",
      name,
      description,
    ]);
    if (added.code !== 0) throw unavailable(`kb: ${added.reason}`);
    done(`kb:${name}`, "created");
  }

  await file(
    `agents/projects/${name}/notes/overview.md`,
    await template("overview.md", values),
  );
  const index = await readIfPresent(join(w.root, recordsIndex));
  const cell = description.replaceAll("|", "\\|");
  const row =
    `| [${name}](${name}/) | ${cell} | [overview](${name}/notes/overview.md) | notes |`;
  const next = addRow(
    index ?? "# Project Paper Trails — index\n\n",
    name,
    row,
  );
  if (next === undefined) done(recordsIndex, "kept");
  else {
    await replaceFile(join(w.root, recordsIndex), next);
    done(recordsIndex, index === undefined ? "created" : "updated");
  }

  if (p.list.text === undefined) done(p.list.file, "kept");
  else {
    await replaceFile(join(w.root, p.list.file), p.list.text);
    done(p.list.file, "updated");
  }
}

/** projectCreate runs wk project create.
 *
 * Parameters:
 *   w (Workspace) — the workspace
 *   args (string[]) — NAME, the language and the kind
 *   options (Map<string, string>) — "description" and "section", if given
 *
 * Returns:
 *   Promise<Result> — an item for each thing done; a failure part way is
 *   reported after what was done before it. Failed checks are thrown and
 *   write nothing.
 *
 * Example:
 *   await projectCreate(w, ["frob", "go", "module"], new Map([["description", "Frobs."]]));
 */
export async function projectCreate(
  w: Workspace,
  args: string[],
  options: Map<string, string>,
): Promise<Result> {
  const plan = await check(w, args, options);
  const items: Item[] = [];
  const failures: Failure[] = [];
  try {
    await apply(plan, items);
  } catch (err) {
    const f = asFailure(err);
    failures.push(
      f.code === 70 ? new Failure(f.message, "io", 74) : f,
    );
  }
  return {
    text: lines(items.map((i) => `${i.path}\t${i.result}`)),
    data: { items },
    failures,
  };
}
