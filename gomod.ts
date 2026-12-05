// gomod.ts reads go.mod files and compares module versions. Nothing here
// touches a file or runs a program.
import { compare, format, parse, tryParse } from "@std/semver";
import type { SemVer } from "@std/semver";

/** Requirement is one module requirement read from a go.mod file.
 *
 * Example:
 *   const r: Requirement = { path: "github.com/me/fdx", version: "v1.0.6", indirect: false };
 */
export type Requirement = {
  path: string;
  version: string;
  indirect: boolean;
};

/** GoMod holds the parts of a go.mod file this tool needs.
 *
 * Example:
 *   const m: GoMod = { module: "github.com/me/scripttool", requires: [], replaced: [] };
 */
export type GoMod = {
  module: string;
  requires: Requirement[];
  replaced: string[];
};

/** parseGoMod reads the module path, requirements and replaced module paths
 * from the text of a go.mod file. Both single-line and block forms of
 * `require` and `replace` are understood.
 *
 * Parameters:
 *   text (string) — the contents of a go.mod file
 *
 * Returns:
 *   GoMod — module path, requirements, and the paths named on the left of replace
 *
 * Example:
 *   const m = parseGoMod("module example.com/a\n\nrequire example.com/b v1.2.3 // indirect\n");
 *   // m.requires[0] => { path: "example.com/b", version: "v1.2.3", indirect: true }
 */
export function parseGoMod(text: string): GoMod {
  const result: GoMod = { module: "", requires: [], replaced: [] };
  let block = "";
  for (const raw of text.split("\n")) {
    const commentAt = raw.indexOf("//");
    const comment = commentAt >= 0 ? raw.slice(commentAt + 2).trim() : "";
    let line = (commentAt >= 0 ? raw.slice(0, commentAt) : raw).trim();
    if (line === "") continue;
    if (block !== "") {
      if (line === ")") {
        block = "";
        continue;
      }
    } else {
      const m = line.match(
        /^(module|require|replace|exclude|retract|go|toolchain|godebug|tool|ignore)\b\s*(.*)$/,
      );
      if (m === null) continue;
      const [, keyword, rest] = m;
      if (keyword === "module") {
        result.module = rest.replace(/^"|"$/g, "");
        continue;
      }
      if (rest === "(") {
        block = keyword;
        continue;
      }
      block = "";
      if (keyword !== "require" && keyword !== "replace") continue;
      line = rest;
      addEntry(result, keyword, line, comment);
      continue;
    }
    addEntry(result, block, line, comment);
  }
  return result;
}

function addEntry(mod: GoMod, keyword: string, line: string, comment: string) {
  const fields = line.split(/\s+/);
  if (keyword === "require" && fields.length >= 2) {
    mod.requires.push({
      path: fields[0],
      version: fields[1],
      indirect: comment.split(/[\s;]+/).includes("indirect"),
    });
  } else if (keyword === "replace" && fields.length >= 1) {
    mod.replaced.push(fields[0]);
  }
}

/** RepoLocation says where a module's release tags live.
 *
 * Example:
 *   const loc: RepoLocation = { repo: "github.com/me/knowledge", tagPrefix: "semantic/", major: 0 };
 */
export type RepoLocation = {
  /** repo is the repository path: host, owner and name. */
  repo: string;
  /** tagPrefix is the subdirectory prefix of a nested module's tags, or "". */
  tagPrefix: string;
  /** major is the major version from a /vN suffix, or 0 when there is none. */
  major: number;
};

/** locateModule splits a GitHub-style module path into its repository, the
 * tag prefix of a module in a subdirectory, and the major version suffix.
 *
 * Parameters:
 *   modulePath (string) — a module path such as github.com/me/knowledge/semantic
 *
 * Returns:
 *   RepoLocation — repository path, tag prefix and major version
 *
 * Example:
 *   locateModule("github.com/me/foo/sub/v2");
 *   // => { repo: "github.com/me/foo", tagPrefix: "sub/", major: 2 }
 */
export function locateModule(modulePath: string): RepoLocation {
  const parts = modulePath.split("/");
  const repo = parts.slice(0, 3).join("/");
  let rest = parts.slice(3);
  let major = 0;
  const last = rest[rest.length - 1];
  const vm = last?.match(/^v([2-9]|[1-9][0-9]+)$/);
  if (vm) {
    major = Number(vm[1]);
    rest = rest.slice(0, -1);
  }
  return {
    repo,
    tagPrefix: rest.length > 0 ? rest.join("/") + "/" : "",
    major,
  };
}

/** latestRelease picks the highest release version from a repository's tags
 * for one module. Pre-release tags, tags of other nested modules and tags of
 * other major versions are skipped.
 *
 * Parameters:
 *   tags (string[]) — tag names, without refs/tags/
 *   loc (RepoLocation) — from locateModule
 *
 * Returns:
 *   string | undefined — the latest release, like "v1.0.5", or undefined when there is none
 *
 * Example:
 *   latestRelease(["v1.0.4", "v1.0.5", "v1.1.0-rc1"], locateModule("github.com/me/fountain"));
 *   // => "v1.0.5"
 */
export function latestRelease(
  tags: string[],
  loc: RepoLocation,
): string | undefined {
  let best: SemVer | undefined;
  for (const tag of tags) {
    if (!tag.startsWith(loc.tagPrefix + "v")) continue;
    const v = tryParse(tag.slice(loc.tagPrefix.length + 1));
    if (v === undefined || v.prerelease?.length) continue;
    if (loc.major >= 2 ? v.major !== loc.major : v.major >= 2) continue;
    if (best === undefined || compare(v, best) > 0) best = v;
  }
  return best === undefined ? undefined : "v" + format(best);
}

/** Status is the verdict on one requirement. */
export type Status =
  | "current"
  | "ahead"
  | "stale"
  | "unreleased"
  | "replaced"
  | "unknown";

/** classify compares a required version with the latest release.
 *
 * Parameters:
 *   required (string) — the version in go.mod, a release or a pseudo-version
 *   latest (string | undefined) — the latest release, if there is one
 *
 * Returns:
 *   Status — current (equal), ahead (newer, unreleased), stale (older),
 *   unreleased (no release exists), or unknown (a version that is not semver)
 *
 * Example:
 *   classify("v0.0.10", "v0.0.11"); // "stale"
 *   classify("v0.0.12-0.20261201120000-abcdef123456", "v0.0.11"); // "ahead"
 */
export function classify(required: string, latest: string | undefined): Status {
  if (latest === undefined) return "unreleased";
  const r = tryParse(required.replace(/^v/, ""));
  if (r === undefined) return "unknown";
  const c = compare(r, parse(latest.slice(1)));
  return c === 0 ? "current" : c > 0 ? "ahead" : "stale";
}

/** goDirective returns the version on the go line of a go.mod file.
 *
 * Parameters:
 *   text (string) — the contents of a go.mod file
 *
 * Returns:
 *   string | undefined — the version, such as "1.27.4", or undefined without a go line
 *
 * Example:
 *   goDirective("module a\n\ngo 1.27.4\n"); // "1.27.4"
 */
export function goDirective(text: string): string | undefined {
  return text.match(/^go[ \t]+(\d\S*)/m)?.[1];
}
