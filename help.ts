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

# OPTIONS

-h, --help
: display help

-v, --version
: display the version

-l, --license
: display the license

-j, --json
: write results, and failures, as JSON

# EXIT STATUS

0
: success

1
: no project or repository of that name

2
: bad command line, or unknown help topic

65
: a codemeta.json or a repository could not be read

66
: no workspace, or a named input is missing

69
: git is not available

70
: an unclassified error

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
`;

const index = `# TOPICS

index
: this list

project
: listing and showing projects

repo
: the state of repositories
`;

/** The help topics by name; the empty name is the main page. */
export const topics = new Map<string, string>([
  ["", page("wk", main)],
  ["index", page("wk-index", index)],
  ["project", page("wk-project", project)],
  ["repo", page("wk-repo", repo)],
]);
