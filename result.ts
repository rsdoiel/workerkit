// result.ts is what a command hands back to be printed.
import { Failure } from "./errors.ts";

/** Result is what a command prints, and any failures met along the way.
 *
 * Example:
 *   const r: Result = { text: "a\n", data: { projects: ["a"] }, failures: [] };
 */
export type Result = {
  text: string;
  data: object;
  failures: Failure[];
  /** Lines for standard error that are not failures. */
  notes?: string[];
  /** The exit code when nothing failed; 0 if absent. */
  status?: number;
};

/** lines ends each row with a newline.
 *
 * Parameters:
 *   rows (string[]) — the lines
 *
 * Returns:
 *   string
 *
 * Example:
 *   lines(["a", "b"]); // "a\nb\n"
 */
export const lines = (rows: string[]) => rows.map((r) => r + "\n").join("");

/** dash writes an absent value as "-".
 *
 * Parameters:
 *   v (string | number | null | undefined) — the value
 *
 * Returns:
 *   string
 *
 * Example:
 *   dash(null); // "-"
 */
export const dash = (v: string | number | null | undefined) =>
  v === null || v === undefined || v === "" ? "-" : String(v);
