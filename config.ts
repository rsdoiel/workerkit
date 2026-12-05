// config.ts reads wk.json, the workspace's settings, at the workspace root.
import { join } from "@std/path";
import { Failure } from "./errors.ts";

const name = "wk.json";

/** Config holds the settings of a workspace.
 *
 * Example:
 *   const c: Config = { modulePrefix: "github.com/me/" };
 */
export type Config = {
  /** modulePrefix begins the module paths of the author's own Go modules. */
  modulePrefix: string;
};

const bad = (m: string) => new Failure(m, "config", 78);

/** ProjectConfig holds the settings project create needs as well.
 *
 * Example:
 *   const c: ProjectConfig = await loadProjectConfig(w.root);
 */
export type ProjectConfig = Config & {
  copyrightHolder: string;
  /** author is copied into codemeta.json as written. */
  author: unknown[];
  /** license is the license's URL. */
  license: string;
  /** licenseText is the content of the file licenseFile names. */
  licenseText: string;
  /** section is the project list heading new entries go under, if set. */
  section?: string;
};

/** loadProjectConfig reads wk.json and the license file it names.
 *
 * Parameters:
 *   root (string) — the workspace root
 *
 * Returns:
 *   Promise<ProjectConfig> — throws a config Failure naming the member that is
 *   missing, or the license file when it cannot be found
 *
 * Example:
 *   (await loadProjectConfig(w.root)).copyrightHolder;
 */
export async function loadProjectConfig(root: string): Promise<ProjectConfig> {
  const { modulePrefix } = await loadConfig(root);
  const doc = JSON.parse(await Deno.readTextFile(join(root, name)));
  const text = (member: string) => {
    const v = doc[member];
    if (typeof v !== "string" || v === "") {
      throw bad(`${name}: it needs "${member}"`);
    }
    return v;
  };
  const copyrightHolder = text("copyrightHolder");
  if (!Array.isArray(doc.author) || doc.author.length === 0) {
    throw bad(`${name}: it needs "author", a list`);
  }
  const license = text("license");
  const licenseFile = text("licenseFile");
  let licenseText: string;
  try {
    licenseText = await Deno.readTextFile(join(root, licenseFile));
  } catch (err) {
    if (!(err instanceof Deno.errors.NotFound)) throw err;
    throw bad(`${name}: licenseFile ${licenseFile} not found`);
  }
  return {
    modulePrefix,
    copyrightHolder,
    author: doc.author,
    license,
    licenseText,
    section: doc.section === undefined ? undefined : text("section"),
  };
}

/** loadConfig reads wk.json. Members it does not know are ignored.
 *
 * Parameters:
 *   root (string) — the workspace root
 *
 * Returns:
 *   Promise<Config> — modulePrefix ends in "/"; throws a config Failure when
 *   the file or a needed member is missing or malformed
 *
 * Example:
 *   (await loadConfig(w.root)).modulePrefix; // "github.com/me/"
 */
export async function loadConfig(root: string): Promise<Config> {
  const wanted = 'it needs "modulePrefix", such as "github.com/NAME/"';
  let text: string;
  try {
    text = await Deno.readTextFile(join(root, name));
  } catch (err) {
    if (!(err instanceof Deno.errors.NotFound)) throw err;
    throw bad(`no ${name} in ${root}; ${wanted}`);
  }
  let doc;
  try {
    doc = JSON.parse(text);
  } catch (err) {
    throw bad(`${name}: ${(err as Error).message.split("\n")[0]}`);
  }
  const prefix = doc?.modulePrefix;
  if (typeof prefix !== "string" || prefix === "") {
    throw bad(`${name}: ${wanted}`);
  }
  return { modulePrefix: prefix.endsWith("/") ? prefix : prefix + "/" };
}
