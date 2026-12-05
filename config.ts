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
