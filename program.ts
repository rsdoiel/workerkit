// program.ts decides what the cli kind of wk project create may add to a Go
// module, from what is already there.
import { join } from "@std/path";
import { exists } from "./repos.ts";
import { readIfPresent } from "./workspace.ts";

/** goFiles lists the names of the .go files of a directory, if it is there. */
async function goFiles(dir: string): Promise<string[]> {
  const names: string[] = [];
  try {
    for await (const e of Deno.readDir(dir)) {
      if (!e.isDirectory && e.name.endsWith(".go")) names.push(e.name);
    }
  } catch (err) {
    if (!(err instanceof Deno.errors.NotFound)) throw err;
  }
  return names.sort();
}

/** packageOf reads the package clause of Go source, or undefined for a file
 * that has none or is built only on request. */
function packageOf(text: string): string | undefined {
  if (/^\/\/go:build ignore\s*$/m.test(text)) return undefined;
  const before = /^(?:\s|\/\/[^\n]*|\/\*[\s\S]*?\*\/)*/;
  return text.replace(/^\uFEFF/, "").replace(before, "")
    .match(/^package\s+([\p{L}_][\p{L}\p{N}_]*)/u)?.[1];
}

/** rootPackages names the packages of the Go files at the root of a module,
 * leaving out tests and the files Go ignores.
 *
 * Parameters:
 *   dir (string) — the module's directory, which need not exist
 *
 * Returns:
 *   Promise<string[]> — each package name once
 *
 * Example:
 *   await rootPackages("/lab/frob"); // ["frob"]
 */
export async function rootPackages(dir: string): Promise<string[]> {
  const found = new Set<string>();
  for (const file of await goFiles(dir)) {
    if (/^[._]|_test\.go$/.test(file)) continue;
    const text = await readIfPresent(join(dir, file));
    const name = text === undefined ? undefined : packageOf(text);
    if (name !== undefined) found.add(name);
  }
  return [...found];
}

/** Program says what to do about a module's command line program: add the
 * files that are missing, or leave a program of another hand alone, reporting
 * its main.go if it has one.
 *
 * Example:
 *   const p: Program = { add: false, keptMain: true };
 */
export type Program = { add: boolean; keptMain: boolean };

/** planProgram looks for a program someone else wrote.
 *
 * Parameters:
 *   dir (string) — the module's directory, which need not exist
 *   name (string) — the project
 *
 * Returns:
 *   Promise<Program> — nothing is changed
 *
 * Example:
 *   await planProgram("/lab/frob", "frob"); // { add: true, keptMain: false }
 */
export async function planProgram(dir: string, name: string): Promise<Program> {
  const command = join(dir, "cmd", name);
  const library = join(dir, "internal", "cli");
  const foreign = (await goFiles(command)).some((f) => f !== "main.go") ||
    (await goFiles(library)).some((f) => f !== "cli.go" && f !== "cli_test.go");
  const main = await exists(join(command, "main.go"));
  const add = !foreign && !(main && !await exists(join(library, "cli.go")));
  return { add, keptMain: !add && main };
}
