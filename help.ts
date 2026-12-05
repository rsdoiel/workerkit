// help.ts holds the manual pages printed by wk help.
import { releaseDate, releaseHash, version } from "./version.ts";

const page = (name: string, body: string) =>
  `%${name}(1) user manual | version ${version} ${releaseHash}
% R. S. Doiel
% ${releaseDate}

${body}`;

const main = `# NAME

wk — curate a workspace of projects

# SYNOPSIS

wk [OPTIONS] NOUN VERB [PARAMETERS]

# DESCRIPTION

wk works in a workspace: the nearest directory, from the current one upward,
that holds Experiments.md or Projects.md. A project is an entry in that
file's definition lists.

A file wk writes is written beside its place and then moved there, so that a
run that fails leaves no file cut short. A run that is killed may leave a file
ending .tmp.

# COMMANDS

help [TOPIC]
: this page, or a topic; "wk help index" lists the topics

project list
: the listed projects, one per line

project show [NAME]
: one project; without NAME, the one containing the current directory

project create NAME go module|cli [--description TEXT] [--section NAME]
: set up a new project, or adopt a directory

repo status [NAME]
: the state of the workspace's repositories

repo clone [NAME...]
: clone listed projects that are missing

repo pull [NAME...]
: fetch and fast-forward clones

repo ignore [--write]
: nested repositories that .gitignore misses

deps check [NAME...]
: requirements on your own Go modules that are out of date

release order
: the Go modules that need a release, in order

release check [NAME]
: where a project is not consistent for release

codemeta sync [NAME...] [--write]
: bring codemeta.json into step with go.mod

handoff new SLUG [PROJECT|workspace]
: start a hand-off and point STATE.md at it

# OPTIONS

-h, --help
: display help

-v, --version
: display the version

-l, --license
: display the license

-j, --json
: write results, and failures, as JSON

-w, --write
: make the changes a command reports; repo ignore and codemeta sync only

--description TEXT
: one line describing the project; project create only

--section NAME
: the project list heading for a new entry; project create only

# PROGRAMS

wk runs other programs, which must be on PATH: git for repo, deps, release and
project create; go for release check of a Go project and for project create;
cmt and kb for project create.

# CONFIGURATION

project create, deps, release and codemeta read wk.json at the workspace root:

~~~
{ "modulePrefix": "github.com/NAME/" }
~~~

project create also needs copyrightHolder, author (a list, copied into
codemeta.json), license (its URL), licenseFile (a file in the workspace holding
its text) and section (the project list heading for new entries).

modulePrefix begins the paths of your own Go modules. The Go commands work on the go.mod
files at the root of each listed, cloned project and in the directories
immediately below it.

# EXIT STATUS

0
: success

1
: no project or repository of that name; no URL to clone; a repository that
  has diverged or whose local changes are in the way; a directory that is not
  ignored, a stale requirement, or a codemeta.json out of step, without
  --write; a failed release check; a directory project create cannot adopt

2
: bad command line, or unknown help topic

65
: a codemeta.json, go.mod or repository could not be read, a URL is
  unsupported, modules require each other in a cycle, or a hand-off has no State
  Recap

66
: no workspace, a named input is missing, or repo ignore found no Git
  repository at the workspace root

69
: a program wk needs is not available or fails, a remote could not be
  reached, go reports no release version, or there is no knowledge base

70
: an unclassified error

73
: a directory or repository could not be created, or STATE.md is not a link

74
: a write failed

77
: the system refused access

78
: wk.json is missing or incomplete
`;

const project = `# NAME

wk project — the projects of a workspace

# SYNOPSIS

wk project list

wk project show [NAME]

wk project create NAME go module|cli [--description TEXT] [--section NAME]

# DESCRIPTION

project list
: names in the order listed

project show
: name, section, url, directory, version, status, languages, records and
  description; "-" marks a value that is absent. The records are the project's
  directory under agents/projects. Without NAME it shows the project
  containing the current directory.

Neither changes anything.

project create makes NAME/ a Git repository with codemeta.json, LICENSE,
README.md, .gitignore, go.mod, NAME.go and NAME_test.go, and has cmt write
version.go and CITATION.cff. It ignores NAME/ in the workspace repository, adds
the project to the knowledge base with kb, writes its overview and row under
agents/projects, and lists it in the project list.

The cli kind is a module with a program: it also adds cmd/NAME/main.go,
internal/cli/cli.go and its test. The program has --help, --version and
--license. Nothing is added beside a program of another layout: other Go files
in cmd/NAME or internal/cli, or a main.go without cli.go. A root of package
main is refused.

A root package not named NAME is refused when version.go or NAME.go would be
written beside it.

It never overwrites a file, so it adopts an existing directory, and running it
again finishes what is missing. Source files are not added to a directory that
has Go sources. Without --description, the one in codemeta.json is used.

NAME is lowercase letters, digits and _, starting with a letter, and not a Go
keyword, main or workspace. Everything is checked before anything is written,
including that git, go, cmt and kb run and that the workspace has a knowledge
base. A later failure leaves what was done, except that the files a failing cmt
was asked for are removed. Each item is printed as created, updated or kept. It
does not commit, push or create a repository on a host.
`;

const repo = `# NAME

wk repo — the Git repositories of a workspace

# SYNOPSIS

wk repo status [NAME]

wk repo clone [NAME...]

wk repo pull [NAME...]

wk repo ignore [--write]

# DESCRIPTION

repo status prints tab-separated name, state, branch, ahead, behind and kind,
with "-" for a value that is absent. It reports the workspace repository
(named "."), then every listed project, then unlisted repositories, named by
path.

The state is clean, dirty (including untracked files), not-git or missing.
Ahead and behind compare with the upstream as last fetched; no remote is
contacted, and nothing is changed.

Unlisted repositories are searched for three levels deep, skipping hidden
directories, Reference, tmp, node_modules, vendor and testdata. Symbolic links
are not followed.

A repository that cannot be read is reported on standard error; the others are
still listed.

repo clone clones listed projects that have a URL and no directory into the
directory named after the project; without NAME, all of them. https URLs at
GitHub, Codeberg, GitLab and Bitbucket are cloned over SSH. Other https, ssh
and git@host: URLs are used as written; anything else is refused. The results
are cloned, present, no-url and failed.

repo pull fetches, then fast-forwards the current branch to its upstream. It
never merges, rebases or discards local changes. Without NAME it takes every
listed project that is a clone; NAME may be anything repo status reports,
including "." and unlisted repositories. The results are updated, current,
no-upstream, diverged, blocked and failed.

Both act without asking. Every name is checked before anything is done, then
every project is attempted; the exit status is that of the first failure. Each
project with something to say gets a tab-separated name and result line;
present and current are listed only for projects named. Counts go to standard
error.

repo ignore looks below the workspace root for directories holding .git or
.ignore_this that git does not ignore, and prints their paths, exiting 1 if
there are any. It looks inside neither those, nor ignored directories, nor
symbolic links; submodules are left alone, and a personal exclude file does not
count. With --write it appends an anchored entry for each to .gitignore,
keeping the text already there.
`;

const deps = `# NAME

wk deps — requirements on your own Go modules

# SYNOPSIS

wk deps check [NAME...]

# DESCRIPTION

deps check compares each requirement on a module under modulePrefix (see "wk
help") with that module's latest release: the highest version tag, without a
pre-release part, that its repository has. It asks the host over https and
changes nothing. A newer version, such as a pseudo-version, counts as ahead.

It prints tab-separated directory, required module, version, latest release and
status: current, ahead, stale, unreleased, replaced or unknown. Without NAME it
lists only stale, replaced and unknown requirements; naming projects lists all
of theirs. Commands that would bring stale ones up to date go to standard
error. The exit status is 1 if anything is stale.
`;

const release = `# NAME

wk release — release order and release checks

# SYNOPSIS

wk release order

wk release check [NAME]

# DESCRIPTION

release order writes, as Markdown, the modules that need a release, ordered so
that each needs only one. A released module is listed when a direct requirement
was added, removed or changed since its latest release tag, or when it directly
requires a listed module. A module follows every listed module it requires;
modules of one stage are independent. Modules never released are named apart.

Tags are read from the local clones, so fetch them first if releases were made
elsewhere. The go.mod compared is the one in the working tree. Nothing is
changed.

release check says whether a listed, cloned project is consistent for
release; without NAME, the one containing the current directory. It writes
nothing, and asks origin about the tag and the branch. The version meant is
that of codemeta.json. Every check is run:

version
: codemeta.json has a version

version-file
: version.go and version.ts, where present, carry it; go.mod needs version.go,
  and deno.json without a go.mod needs version.ts

citation
: CITATION.cff carries the version, and datePublished as date-released

date
: datePublished and dateModified are today

installer
: installer.sh and installer.ps1, where present, default to the version or to
  latest

tag
: the version is not yet tagged here or on origin

notes
: releaseNotes is written, and differs from that at the highest v* tag

requirements
: codemeta sync would report no difference

go-version
: go.mod's go line is not older than the Go in use, and modules one level
  below state the same

committed
: tracked files have no uncommitted changes, and HEAD is the tip of the same
  branch on origin. Untracked files that are not ignored are warned about

It prints a tab-separated check and message for each failure; --json lists
every check as ok, failed, skipped (it does not apply) or error (it could not
be run). The exit status is 1 if a check fails. When one cannot be run, the
others still are, and the status is that of the error.
`;

const codemeta = `# NAME

wk codemeta — codemeta.json and go.mod

# SYNOPSIS

wk codemeta sync [NAME...] [--write]

# DESCRIPTION

codemeta sync reports where softwareRequirements differs from go.mod: the Go
version and each direct requirement on a module under modulePrefix. An indirect
requirement is updated if listed and never added; nothing is removed. A "Go >="
entry in programmingLanguage follows the Go version.

It prints tab-separated directory, add or update, member, old value and new
value, and exits 1 if there are any. With --write it rewrites only the members
that differ, and names the cmt command that regenerates derived files.

A missing codemeta.json is warned about, but is an error at the root of a
project named.
`;

const handoff = `# NAME

wk handoff — the hand-offs of a workspace

# SYNOPSIS

wk handoff new SLUG [PROJECT|workspace]

# DESCRIPTION

handoff new writes YYYYMMDD-SLUG.md, dated today, in the hand-off directory of
a project under agents/projects, or of the workspace under agents. Without a
scope it takes the project containing the current directory. SLUG is lowercase
letters and digits, joined by - or .

The State Recap is copied from the file STATE.md points at, which is named as
previous, and the Session Log is left to be written, as are the model and a
better title. The author is $USER.

STATE.md is then pointed at the new file. It shows the old State Recap until
you edit it. A first hand-off has nothing to carry forward and is not linked:
write its State Recap and run the same command again.

An existing hand-off is never overwritten. A STATE.md that is not a symbolic
link (73), that points at nothing (66) or at a file without a State Recap (65)
stops the command before anything is written.
`;

const index = `# TOPICS

index
: this list

project
: listing, showing and creating projects

repo
: the state, cloning, updating and ignoring of repositories

deps
: stale requirements on your own Go modules

release
: whether a project can be released, and in which order Go modules are

codemeta
: keeping codemeta.json in step with go.mod

handoff
: starting a hand-off
`;

/** The help topics by name; the empty name is the main page. */
export const topics = new Map<string, string>([
  ["", page("wk", main)],
  ["index", page("wk-index", index)],
  ["project", page("wk-project", project)],
  ["repo", page("wk-repo", repo)],
  ["deps", page("wk-deps", deps)],
  ["release", page("wk-release", release)],
  ["codemeta", page("wk-codemeta", codemeta)],
  ["handoff", page("wk-handoff", handoff)],
]);
