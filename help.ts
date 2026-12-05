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

# COMMANDS

help [TOPIC]
: this page, or a topic; "wk help index" lists the topics

project list
: the listed projects, one per line

project show [NAME]
: one project; without NAME, the one containing the current directory

repo status [NAME]
: the state of the workspace's repositories

repo clone [NAME...]
: clone listed projects that are missing

repo pull [NAME...]
: fetch and fast-forward clones

repo ignore [--write]
: nested repositories that .gitignore misses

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
: make the changes a command reports; repo ignore only

# EXIT STATUS

0
: success

1
: no project or repository of that name; no URL to clone; a repository that
  has diverged or whose local changes are in the way; a directory that is not
  ignored, without --write

2
: bad command line, or unknown help topic

65
: a codemeta.json or a repository could not be read, or a URL is unsupported

66
: no workspace, a named input is missing, or repo ignore found no Git
  repository at the workspace root

69
: git is not available, or a clone or fetch could not be completed

70
: an unclassified error

74
: a write failed

77
: the system refused access
`;

const project = `# NAME

wk project — the projects of a workspace

# SYNOPSIS

wk project list

wk project show [NAME]

# DESCRIPTION

project list
: names in the order listed

project show
: name, section, url, directory, version, status, languages, records and
  description; "-" marks a value that is absent. The records are the project's
  directory under agents/projects. Without NAME it shows the project
  containing the current directory.

Neither changes anything.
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

const index = `# TOPICS

index
: this list

project
: listing and showing projects

repo
: the state, cloning, updating and ignoring of repositories
`;

/** The help topics by name; the empty name is the main page. */
export const topics = new Map<string, string>([
  ["", page("wk", main)],
  ["index", page("wk-index", index)],
  ["project", page("wk-project", project)],
  ["repo", page("wk-repo", repo)],
]);
