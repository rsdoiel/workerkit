// files.ts writes files so that a run that dies partway leaves none cut short:
// the text goes into a temporary file beside the target, which is then moved
// into place. A run that is killed may leave the temporary file, ending .tmp.
import { dirname } from "@std/path";
import { exists } from "./repos.ts";

/** place writes text beside a path and moves it there in one step. */
async function place(path: string, text: string, mode?: number) {
  const next = `${path}.${crypto.randomUUID()}.tmp`;
  try {
    await Deno.writeTextFile(next, text, { createNew: true });
    if (mode !== undefined && Deno.build.os !== "windows") {
      await Deno.chmod(next, mode & 0o7777);
    }
    await Deno.rename(next, path);
  } catch (err) {
    await Deno.remove(next).catch(() => {});
    throw err;
  }
}

/** writeNew writes a file unless something is already there, making the
 * directories above it.
 *
 * Parameters:
 *   path (string) — the file
 *   text (string) — its contents
 *
 * Returns:
 *   Promise<"created" | "kept"> — "kept" when the path was taken
 *
 * Example:
 *   await writeNew("/lab/frob/README.md", "# frob\n"); // "created"
 */
export async function writeNew(
  path: string,
  text: string,
): Promise<"created" | "kept"> {
  if (await exists(path)) return "kept";
  await Deno.mkdir(dirname(path), { recursive: true });
  await place(path, text);
  return "created";
}

/** replaceFile gives a file new contents, or writes it when it is not there. A
 * symbolic link stays one, and its target is rewritten. The file keeps its
 * permissions, and one that may not be written is refused. Other hard links to
 * it keep the old contents.
 *
 * Parameters:
 *   path (string) — the file, in a directory that is there
 *   text (string) — its new contents
 *
 * Returns:
 *   Promise<void> — throws what the file system reports
 *
 * Example:
 *   await replaceFile("/lab/.gitignore", "/frob\n");
 */
export async function replaceFile(path: string, text: string): Promise<void> {
  if (!await exists(path)) return await place(path, text);
  const real = await Deno.realPath(path);
  // A rename would get past a file's own permissions, so ask for them first.
  (await Deno.open(real, { write: true })).close();
  await place(real, text, (await Deno.stat(real)).mode ?? undefined);
}
