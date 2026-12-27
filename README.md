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

Fetching is not its work: whatever fetches hands the files over.

## The five commands

| | |
| --- | --- |
| `declare` | name a source: what it is, who brings it, how often |
| `put` | hand over files or rows (JSON Lines); what is there already is not stored twice |
| `latest` | get something back: a file, a row by its id, or whatever a cited line points to |
| `ls` | one line per source |
| `check` | what is missing, late, damaged or shrunk |

`ls`, `check`, `latest` and `put` take `--json`. Exit codes: 0 fine, 1 refused or a problem, 2 not understood,
3 stored but marked, 4 could not be done or looked up.

## More

- For agents: [`skills/keep/SKILL.md`](skills/keep/SKILL.md)
- What is on disk, and how to read it without `keep`: [`docs/format.md`](docs/format.md)
- What it is and what it will not become: [`docs/core-belief.md`](docs/core-belief.md),
  [`docs/anti-patterns.md`](docs/anti-patterns.md)
- It is young: the format on disk stays readable, the flags may still change. What you ran into belongs in an
  issue: the command, what it answered, what you expected.

MIT
