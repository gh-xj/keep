# keep

Agents write conclusions; months later somebody asks what one of them rests on, and the page is gone. `keep`
stores the original behind it: byte for byte, each once, in plain folders you can read without `keep`. It gives
a line to cite the original by, and it says when something is missing or damaged.

One Go binary for macOS and Linux. No network, no daemon, no database, no model. It never deletes or changes
what it holds, or what you hand it.

## Two minutes

```sh
go install github.com/gh-xj/keep/cmd/keep@latest      # or an archive from the releases page

keep declare evidence --kind files --what "pages and letters I cite" --who me --every none
curl -sL https://example.com | keep put evidence --name example.html --refs --note from=https://example.com -
```

The second command prints a line such as

    keep:evidence/example.html sha256:25ddf2c883e0d195

Paste it beside the conclusion. Then

```sh
keep latest 'keep:evidence/example.html sha256:25ddf2c883e0d195'     # the original, by its hash
keep check --refs-in report.md                                       # every such line in a report: is it there, unchanged
```

To try it without touching your home folder, set `KEEP_ROOT` and `KEEP_SOURCES` to two paths of your own.

## A project's own `.keep`

A project can carry its originals with it, in a folder `.keep`:

```sh
cd ~/projects/trips
keep declare trips --here --what "pages the plans rest on" --who me
keep add trips:W-0040 page.html --from https://example.org/page
keep add trips:W-0040 -- echo hello
```

A task is said whole, `PROJECT:TASK`, from any folder; a number alone is refused, because every project has
its own. The first `add` prints the line to cite, such as

    keep:trips/W-0040/page.html sha256:2c8b08da5ce60398

Several computers may store into a synced project at once. Git gets the rules and the hashes, not the
originals. See [`docs/format.md`](docs/format.md#a-projects-own-keep).

## Data that comes in every day

A source can also be something that is fetched again and again: an export, a table, a folder of statements. Say
how often it should come, and `keep check` reports the day it did not, the month that is missing, the file that
came back at half its size.

```sh
keep declare bank --kind files --what "monthly statements" --who me --every 31d
keep put bank --covers 2026-11 november.pdf
keep check                                            # exit 1 and one line per problem
keep ls
```

Fetching is not its work: whatever fetches hands the files over. What a command prints can be handed over with
the command line and how it ended, so that a failure is not taken for an answer:

```sh
keep add . --source evidence --name rows.csv -- sqlite3 -csv my.db 'select * from fee'   # exit 3: it failed, and is kept
keep diff evidence rows.csv                                                          # what changed since the last time
keep check --refs-in reports/                                                        # every citation in a folder of texts
```

## The seven commands

| | |
| --- | --- |
| `declare` | name a source: what it is, who brings it, how often |
| `put` | hand over files or rows (JSON Lines), with the period they cover, or say that there was nothing |
| `add` | store files, standard input or what a command printed in the folder of a task, and print the lines to cite them by |
| `latest` | get something back: a file, a row by its id, or whatever a cited line points to |
| `diff` | what differs: two cited lines, or the newest version of a name and the one before it |
| `ls` | one line per source; `--arrivals`: one line for each time something came |
| `check` | what is missing, late, damaged or shrunk |

`ls`, `check`, `latest`, `put` and `add` take `--json`. Exit codes: 0 fine, 1 refused or a problem (`diff`: they differ),
2 not understood, 3 stored but marked (`add`: or the command failed), 4 could not be done or looked up.

## Why not one of these

They are good at what they are for, and you may want one of them beside `keep`. None of them tells you that what
should have come did not.

- **git** keeps the versions of what you commit, and does not know that a month is missing. It is made for text
  you edit, and [changes line endings](https://git-scm.com/docs/gitattributes) where it is told to.
- **restic** makes encrypted backups. Reading them takes restic and the key, and it has
  [commands to remove old ones](https://restic.readthedocs.io/en/stable/060_forget.html). `keep` is not a
  backup: use restic to back up the folder of `keep`.
- **DVC** versions datasets and models next to code, by
  [small `.dvc` files](https://dvc.org/doc/command-reference/add) that point to the data. Take it when the data
  belongs to a project that computes with it.
- **git-annex** tracks large files across many disks and machines; in git there is
  [a link to a key](https://git-annex.branchable.com/how_it_works/), not the content. Take it when the question
  is which disk has a file.

## Know this before you use it

- What it stores is **plain text on your disk**, with the path a file came from and the name of your machine
  beside it. Encrypt the disk.
- **It does not look for passwords, keys or cookies in what you hand it.** Run a scanner such as
  [gitleaks](https://github.com/gitleaks/gitleaks) over its folder.
- Windows does not work. That a disk is not attached, rather than a folder gone, is only recognised under
  `/Volumes` on macOS.
- By default the data is in `~/.local/share/keep/<source>`, or in the `.keep` of its project, and the
  list of sources in `~/.config/keep/sources.yaml`.

## More

- For agents: [`skills/keep/SKILL.md`](skills/keep/SKILL.md)
- What is on disk, and how to read it without `keep`: [`docs/format.md`](docs/format.md)
- What it is and what it will not become: [`docs/core-belief.md`](docs/core-belief.md),
  [`docs/anti-patterns.md`](docs/anti-patterns.md)
- It is young: before 1.0 the commands and the format on disk may change. Your originals stay as they are, byte for byte, and a release that changes the format comes with a way to convert what you have. What you ran into belongs in an
  issue: the command, what it answered, what you expected. See also [`CONTRIBUTING.md`](CONTRIBUTING.md) and
  [`SECURITY.md`](SECURITY.md).

[MIT](LICENSE). What is built in: [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
