// release_test.ts checks the files a release is built and installed from. No
// test reaches the network: curl and gh are stand-ins, and origin is a bare
// repository on disk. installer.ps1 and release.ps1 are not tested here.
import { assert, assertEquals, assertStringIncludes } from "@std/assert";
import { dirname, fromFileUrl, join } from "@std/path";

const here = fromFileUrl(new URL(".", import.meta.url));
const read = (path: string) => Deno.readTextFile(join(here, path));
const posix = Deno.build.os !== "windows";

const gitEnv = {
  GIT_CONFIG_GLOBAL: "/dev/null",
  GIT_CONFIG_NOSYSTEM: "1",
  GIT_AUTHOR_NAME: "t",
  GIT_AUTHOR_EMAIL: "t@example.org",
  GIT_COMMITTER_NAME: "t",
  GIT_COMMITTER_EMAIL: "t@example.org",
};

async function run(
  program: string,
  args: string[],
  cwd: string,
  env: Record<string, string> = {},
  input = "",
) {
  const child = new Deno.Command(program, {
    args,
    cwd,
    env: { ...gitEnv, ...env },
    stdin: "piped",
    stdout: "piped",
    stderr: "piped",
  }).spawn();
  const writer = child.stdin.getWriter();
  await writer.write(new TextEncoder().encode(input)).catch(() => {});
  await writer.close().catch(() => {});
  const out = await child.output();
  const decode = (b: Uint8Array) => new TextDecoder().decode(b);
  return { code: out.code, text: decode(out.stdout) + decode(out.stderr) };
}

async function must(program: string, args: string[], cwd: string) {
  const out = await run(program, args, cwd);
  assertEquals(out.code, 0, `${program} ${args.join(" ")}: ${out.text}`);
  return out.text.trim();
}

async function put(path: string, text: string, mode?: number) {
  await Deno.mkdir(dirname(path), { recursive: true });
  await Deno.writeTextFile(path, text);
  if (mode !== undefined) await Deno.chmod(path, mode);
}

const there = (path: string) => Deno.stat(path).then(() => true, () => false);

async function temporary(then: (dir: string) => Promise<void>) {
  const dir = await Deno.realPath(await Deno.makeTempDir());
  try {
    await then(dir);
  } finally {
    await Deno.remove(dir, { recursive: true });
  }
}

const version = JSON.parse(await read("codemeta.json")).version;

/** A stand-in for curl: it serves the files of $SERVED by name, and fails as
 * "curl -f" does for the others. Without -f it writes what a server says of a
 * missing file. */
const curl = `#!/bin/sh
fail=no out= url=
while [ $# -gt 0 ]; do
  case "$1" in
  -o) out=$2; shift ;;
  -*o) case "$1" in *f*) fail=yes ;; esac; out=$2; shift ;;
  -*) case "$1" in *f*) fail=yes ;; esac ;;
  *) url=$1 ;;
  esac
  shift
done
file="$SERVED/\${url##*/}"
if [ -f "$file" ]; then cp "$file" "$out"; exit 0; fi
[ $fail = yes ] && exit 22
echo "Not Found" >"$out"
`;

type Install = {
  home: string;
  served: string;
  zip: string;
  sums: string;
  install: () => Promise<{ code: number; text: string }>;
};

/** installing sets up a home, an archive of a pretend wk and its checksums. */
async function installing(then: (i: Install) => Promise<void>) {
  await temporary(async (dir) => {
    const home = join(dir, "home");
    const served = join(dir, "served");
    const content = join(dir, "content");
    await put(join(dir, "bin", "curl"), curl, 0o755);
    await put(join(content, "bin", "wk"), "#!/bin/sh\necho wk\n", 0o755);
    await put(join(content, "man", "man1", "wk.1"), ".TH wk 1\n");
    await put(join(content, "README.md"), "# wk\n");
    await Deno.mkdir(home);
    await Deno.mkdir(served);
    const os = Deno.build.os === "darwin" ? "macOS" : "Linux";
    const machine = await must("uname", ["-m"], dir);
    const zip = `workerkit-v${version}-${os}-${machine}.zip`;
    await must("zip", ["-qr", join(served, zip), "."], content);
    const sums = `workerkit-v${version}-checksums.txt`;
    const sum = await must("sha256sum", [zip], served);
    await put(join(served, sums), `${sum}\n`);
    const install = () =>
      run("/bin/sh", [join(here, "installer.sh")], dir, {
        HOME: home,
        SERVED: served,
        PATH: `${join(dir, "bin")}:${Deno.env.get("PATH")}`,
      });
    await then({ home, served, zip, sums, install });
  });
}

const installerTest = (name: string, fn: (i: Install) => Promise<void>) =>
  Deno.test({ name, ignore: !posix, fn: () => installing(fn) });

installerTest("installer.sh installs the program and its pages", async (i) => {
  const out = await i.install();
  assertEquals(out.code, 0, out.text);
  assert(await there(join(i.home, "bin", "wk")), "no bin/wk");
  assert(await there(join(i.home, "man", "man1", "wk.1")), "no wk.1");
  assertStringIncludes(out.text, "Checksum verified");
});

installerTest("installer.sh runs again over an installation", async (i) => {
  assertEquals((await i.install()).code, 0);
  const out = await i.install();
  assertEquals(out.code, 0, out.text);
});

installerTest("installer.sh keeps an archive it cannot download", async (i) => {
  const downloads = join(i.home, "Downloads");
  await Deno.mkdir(downloads);
  await Deno.rename(join(i.served, i.zip), join(downloads, i.zip));
  const out = await i.install();
  assertEquals(out.code, 0, out.text);
  assert(await there(join(i.home, "bin", "wk")), "no bin/wk");
});

installerTest("installer.sh fails when there is no archive", async (i) => {
  await Deno.remove(join(i.served, i.zip));
  const out = await i.install();
  assert(out.code !== 0, out.text);
  assert(!await there(join(i.home, "Downloads", i.zip)), "left a download");
  assert(!await there(join(i.home, "bin", "wk")), "installed something");
});

installerTest("installer.sh refuses a wrong checksum", async (i) => {
  await put(join(i.served, i.sums), `${"0".repeat(64)}  ${i.zip}\n`);
  const out = await i.install();
  assert(out.code !== 0, out.text);
  assert(!await there(join(i.home, "bin", "wk")), "installed anyway");
});

/** Compile flags: all that precedes the output and the source. */
const flags = (line: string) =>
  line.replace(/^deno compile /, "").split(" --output ")[0].trim();

Deno.test("the Makefile compiles with the flags of deno task build", async () => {
  const build = JSON.parse(await read("deno.json")).tasks.build;
  const made = (await read("Makefile")).match(/^COMPILE = (.*)$/m)?.[1];
  assertEquals(made, flags(build));
});

Deno.test("make installers puts the version in both installers", async () => {
  await temporary(async (dir) => {
    for (const f of ["Makefile", "installer.sh", "installer.ps1"]) {
      await Deno.copyFile(join(here, f), join(dir, f));
    }
    await put(join(dir, "codemeta.json"), '{\n  "version": "9.8.7"\n}\n');
    await must("make", ["installers"], dir);
    // The expression wk release check reads an installer's version with.
    for (const f of ["installer.sh", "installer.ps1"]) {
      const text = await Deno.readTextFile(join(dir, f));
      assertEquals(text.match(/VERSION *= *"([^"]*)"/)?.[1], "9.8.7", f);
      assertEquals(text.split("9.8.7").length, 2, `${f}: one place`);
    }
  });
});

Deno.test("nothing in the Makefile commits, tags or pushes", async () => {
  const text = await read("Makefile");
  assert(!/git +(commit|push|tag|add)|gh +release/.test(text), "it does");
});

/** A stand-in for gh that records how it was called. */
const gh = `#!/bin/sh
echo "gh $*" >>"$CALLS"
[ "$1 $2" = "release view" ] && exit 1
exit 0
`;

type Releasing = {
  repo: string;
  head: () => Promise<string>;
  calls: () => Promise<string>;
  release: (
    args: string[],
    answer: string,
  ) => Promise<{ code: number; text: string }>;
};

/** releasing sets up a pushed repository with two archives in dist. */
async function releasing(then: (r: Releasing) => Promise<void>) {
  await temporary(async (dir) => {
    const repo = join(dir, "workerkit");
    const origin = join(dir, "origin.git");
    await put(join(dir, "bin", "gh"), gh, 0o755);
    await put(
      join(repo, "codemeta.json"),
      '{ "version": "0.0.1", "releaseNotes": "Notes." }\n',
    );
    await put(join(repo, ".gitignore"), "/dist\n*.tmp\n");
    await Deno.copyFile(join(here, "release.bash"), join(repo, "release.bash"));
    await must("git", ["init", "-q", "--bare", "-b", "main", origin], dir);
    await must("git", ["init", "-q", "-b", "main"], repo);
    await must("git", ["add", "-A"], repo);
    await must("git", ["commit", "-q", "-m", "one"], repo);
    await must("git", ["remote", "add", "origin", origin], repo);
    await must("git", ["push", "-q", "origin", "main"], repo);
    for (const name of ["a", "b"]) {
      await put(join(repo, "dist", `workerkit-v0.0.1-${name}.zip`), name);
    }
    const log = join(dir, "calls");
    await then({
      repo,
      head: () => must("git", ["rev-parse", "HEAD"], repo),
      calls: () => Deno.readTextFile(log).catch(() => ""),
      release: (args, answer) =>
        run("bash", ["release.bash", ...args], repo, {
          CALLS: log,
          PATH: `${join(dir, "bin")}:${Deno.env.get("PATH")}`,
        }, answer),
    });
  });
}

const releaseTest = (name: string, fn: (r: Releasing) => Promise<void>) =>
  Deno.test({ name, ignore: !posix, fn: () => releasing(fn) });

const changed = (calls: string) =>
  /gh release (create|upload|edit)/.test(calls);

releaseTest("release.bash drafts a release of HEAD", async (r) => {
  const head = await r.head();
  const out = await r.release([], "y\n");
  assertEquals(out.code, 0, out.text);
  const calls = await r.calls();
  assertStringIncludes(calls, "gh release create v0.0.1 --draft");
  assertStringIncludes(calls, `--target ${head}`);
  for (const file of ["a.zip", "b.zip", "checksums.txt"]) {
    assertStringIncludes(calls, `dist/workerkit-v0.0.1-${file}`);
  }
  assertEquals(await r.head(), head, "it committed");
});

releaseTest("release.bash does nothing unless told y", async (r) => {
  const out = await r.release([], "\n");
  assertEquals(out.code, 0, out.text);
  assert(!changed(await r.calls()), await r.calls());
});

releaseTest("release.bash --dry-run changes nothing", async (r) => {
  const out = await r.release(["--dry-run"], "y\n");
  assertEquals(out.code, 0, out.text);
  assert(!changed(await r.calls()), await r.calls());
});

releaseTest("release.bash refuses a commit that is not pushed", async (r) => {
  await must("git", ["commit", "-q", "--allow-empty", "-m", "two"], r.repo);
  const out = await r.release([], "y\n");
  assert(out.code !== 0, out.text);
  assert(!changed(await r.calls()), await r.calls());
});

releaseTest("release.bash refuses uncommitted changes", async (r) => {
  await put(join(r.repo, ".gitignore"), "/dist\n*.tmp\n/x\n");
  const out = await r.release([], "y\n");
  assert(out.code !== 0, out.text);
  assert(!changed(await r.calls()), await r.calls());
});

releaseTest("release.bash fails when gh does", async (r) => {
  await put(join(r.repo, "..", "bin", "gh"), "#!/bin/sh\nexit 1\n", 0o755);
  const out = await r.release([], "y\n");
  assert(out.code !== 0, out.text);
});
