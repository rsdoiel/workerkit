// errors.ts classifies failures into the workspace's exit codes.

/** Failure is an error that knows its exit class and code.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *   kind (string) — the class name, e.g. "usage"
 *   code (number) — the exit code
 *
 * Example:
 *   throw new Failure("no project named x", "negative", 1);
 */
export class Failure extends Error {
  constructor(message: string, readonly kind: string, readonly code: number) {
    super(message);
  }
}

/** negative: the command ran and the answer is no. Example: throw negative("no project named x"). */
export const negative = (m: string) => new Failure(m, "negative", 1);
/** usage: the command line is wrong. Example: throw usage("unknown option -x"). */
export const usage = (m: string) => new Failure(m, "usage", 2);
/** badData: content read is malformed. Example: throw badData("codemeta.json: bad JSON"). */
export const badData = (m: string) => new Failure(m, "data", 65);
/** noInput: a needed input is missing. Example: throw noInput("no workspace"). */
export const noInput = (m: string) => new Failure(m, "no_input", 66);

/** asFailure turns any thrown value into a Failure, classing system errors.
 *
 * Parameters:
 *   err (unknown) — the thrown value
 *
 * Returns:
 *   Failure — err itself, or a classified wrapper
 *
 * Example:
 *   const f = asFailure(new Deno.errors.PermissionDenied("x")); // f.code === 77
 */
export function asFailure(err: unknown): Failure {
  if (err instanceof Failure) return err;
  const message = err instanceof Error ? err.message : String(err);
  if (
    err instanceof Deno.errors.PermissionDenied ||
    err instanceof Deno.errors.NotCapable
  ) {
    return new Failure(message, "no_permission", 77);
  }
  if (err instanceof Deno.errors.NotFound) return noInput(message);
  return new Failure(message, "internal", 70);
}
