// man_test.ts checks that the manual pages in the repository are what wk help
// prints, and that "make man" renders them with their text intact. Set WK_BIN
// to test a built program.
import { assert, assertEquals } from "@std/assert";
import { fromFileUrl, join, resolve } from "@std/path";

const here = fromFileUrl(new URL(".", import.meta.url));

async function run(
  program: string,
  args: string[],
  cwd = here,
  env: Record<string, string> = {},
) {
  const out = await new Deno.Command(program, { args, cwd, env }).output();
  const decode = (b: Uint8Array) => new TextDecoder().decode(b);
  assert(out.success, `${program} ${args.join(" ")}: ${decode(out.stderr)}`);
  return { stdout: decode(out.stdout), stderr: decode(out.stderr) };
}

async function wk(args: string[]): Promise<string> {
  const built = Deno.env.get("WK_BIN");
  const [program, first] = built ? [resolve(here, built), []] : [
    Deno.execPath(),
    ["run", "--config", join(here, "deno.json"), join(here, "wk.ts")],
  ];
  return (await run(program, [...first, ...args])).stdout;
}

/** The pages wk has, by file name without ".md", with their text. */
async function pages(): Promise<Map<string, string>> {
  const index = await wk(["help", "index"]);
  const found = new Map([["wk.1", await wk(["help"])]]);
  for (const [, topic] of index.matchAll(/^([a-z]+)\n: /gm)) {
    found.set(`wk-${topic}.1`, await wk(["help", topic]));
  }
  assert(found.size > 1, "no topics in wk help index");
  return found;
}

async function committed(): Promise<string[]> {
  const names: string[] = [];
  for await (const e of Deno.readDir(here)) {
    if (/^wk(-[a-z]+)?\.1\.md$/.test(e.name)) names.push(e.name.slice(0, -3));
  }
  return names.sort();
}

Deno.test("the manual pages are what wk help prints", async () => {
  const printed = await pages();
  assertEquals(await committed(), [...printed.keys()].sort(), "pages");
  for (const [name, text] of printed) {
    assertEquals(
      await Deno.readTextFile(join(here, `${name}.md`)),
      text,
      `${name}.md is stale: run make help-pages`,
    );
  }
});

async function installed(program: string): Promise<boolean> {
  try {
    return (await new Deno.Command(program, { args: ["--version"] }).output())
      .success;
  } catch (err) {
    if (err instanceof Deno.errors.NotFound) return false;
    throw err;
  }
}

const tools = await installed("make") && await installed("pandoc") &&
  await installed("man");

const squeezed = (text: string) => text.replace(/\s+/g, " ");

Deno.test({
  name: "make man renders every page with options and brackets intact",
  ignore: !tools,
  fn: async () => {
    const printed = await pages();
    const dir = await Deno.makeTempDir();
    try {
      for (const file of ["Makefile", ...[...printed.keys()]]) {
        const name = file === "Makefile" ? file : `${file}.md`;
        await Deno.copyFile(join(here, name), join(dir, name));
      }
      await run("make", ["man"], dir);
      for (const [name, text] of printed) {
        const shown = await run(
          "man",
          ["--warnings", "--nh", "--nj", "-l", join(dir, "man", "man1", name)],
          dir,
          { MANWIDTH: "200", LC_ALL: "C.UTF-8" },
        );
        assertEquals(shown.stderr, "", `warnings for ${name}`);
        const rendered = squeezed(shown.stdout);
        for (const [token] of text.matchAll(/\[[^\]\n]+\]|--[a-z]+/g)) {
          assert(rendered.includes(token), `${name} lost ${token}`);
        }
      }
    } finally {
      await Deno.remove(dir, { recursive: true });
    }
  },
});
