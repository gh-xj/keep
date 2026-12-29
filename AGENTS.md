# keep

Source of `keep`: one door for data that comes in from outside. One Go binary,
no service, no index. The contract is on disk, not in the flags.

Read before changing anything: [`docs/core-belief.md`](docs/core-belief.md)
(what it is), [`docs/anti-patterns.md`](docs/anti-patterns.md) (NO-1 to NO-10,
cite them), [`docs/invariants.md`](docs/invariants.md) (INV-n, each with a test),
[`docs/format.md`](docs/format.md) (what is on disk).

## Where things are

- `internal/cli/cli.go`: the verbs, all output but that of `diff` and of a command that `add` ran, exit codes (0 fine, 1 refused or
  a problem, 2 not understood, 3 stored but marked, 4 could not be done or looked up).
- `internal/cli/json.go`: `--json` of `ls` and `check`; its names are a contract.
- `internal/cli/diff.go`, `internal/store/diff.go`: `diff`, the line diff and its limits.
- `internal/cli/run.go`, `internal/store/run.go`: `add`, also the command it runs and what that printed.
- `internal/cli/arrivals.go`, `internal/store/history.go`: `ls SOURCE --arrivals`.
- `internal/cli/table.go`: columns, also with Chinese letters.
- `internal/cli/refs.go`: `check --refs-in`, many texts and their references.
- `internal/citetext/`: everything that finds and reads citations in a text; it opens no file and knows no source. `ref.go`: a
  reference, damaged ones too, and the words quoted behind it; `search.go`: where one original is cited; `views.go`: a text with
  its escapes undone; `labels.go`: lines that use the label of a citation.
- `internal/store/refs.go`, `citing.go`: whether what a citation says is there (`Finder`).
- `internal/store/source.go`: `source.yaml`, the list of sources, `declare`.
- `internal/store/project.go`: the `.keep` of a project: its rules, numbers per computer, `look-in`,
  `stays`, large files, its `.gitignore` and `README.md`.
- `internal/store/worktree.go`: the main checkout of a linked git work tree; `hardware_*.go`: which
  machine this is.
- `internal/store/here.go`: where something goes, the nearest `.keep`, names for what has none.
- `internal/store/moved.go`: where an old name is after its folder moved into a project (`Finder.now`, the only place that says it).
- `internal/store/runname.go`: what the output of a command is called; `short.go`: a hash that is too short.
- `internal/store/put.go`: one arrival, from files handed over to one rename.
- `internal/store/list.go`: `put --list`, files that each have their own address.
- `internal/store/rows.go`: when two rows are the same item, and what is new.
- `internal/store/door.go`: plain text in git.
- `internal/secret`: what a login looks like, on a command line, in a note, in an address; it knows nothing of a source and does not import `store`.
- `internal/store/latest.go`: the only place that merges versions.
- `internal/store/check.go`: everything `check` can say.
- `internal/store/cite.go`: one row by its id, its reference; standard input.
- `internal/store/saw.go`: which names were at the source: `--saw`, `latest --gone`.
- `internal/store/problem.go`: the code of each kind of problem; `due.go`: how late a
  period may be.
- `internal/store/known.go`: when `ls` may answer from the last check.
- `internal/store/large.go`: when a file of 64 MB or more is not read again.
- `internal/store/arrival.go`, `times.go`: records, `SHA256SUMS`, spans, periods.

## Rules for changes

- Nothing under `arrivals/` is opened for writing. The only removals in the code
  are inside `.incoming/`, which never holds a finished arrival.
- A problem is one line, without a name of a file or object, and it changes only
  when the problem does.
- No source is named in the code. What differs is declared.
- Old arrivals must stay readable. A new field in `record.json` is optional.
- Real data never becomes a test. Tests make up their rows.

## Verify

`task ci` (a minute or two, parts run side by side; not plain `go test ./...`, see CONTRIBUTING.md). Commit only when it exits 0.
Only the owner pushes, with a tag for each release and never by force.
