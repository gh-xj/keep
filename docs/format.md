# What is on disk

This is the contract. Any program may read it; only `keep` creates files in it,
and only a person or an agent edits `source.yaml`.

```
~/.config/keep/sources.yaml            name: folder, one line per source
<folder>/source.yaml                   what the source declares; edited by hand
<folder>/arrivals/000007/record.json   what this arrival was
<folder>/arrivals/000007/SHA256SUMS    the files below, for `shasum -a 256 -c`
<folder>/arrivals/000007/files/...     the bytes that were new
```

An arrival is one folder. It is built under `<folder>/.incoming/` and moved into
place with one rename, so it is there whole or not at all. Numbers go up by one,
so a missing arrival shows. Files are read-only, and nothing in `arrivals/` is
opened for writing again. The folder may sit on any disk; the default is
`~/.local/share/keep/<name>`.

## Two kinds of source

**rows**: things that keep growing, such as chats. Handed over as one
`<object>.jsonl` per object (a chat, an account), one JSON object per line. Only
lines not kept yet are stored, byte for byte, in `files/<object>.jsonl` of the
new arrival. By hand, one chat is `cat arrivals/*/files/<object>.jsonl`.

**files**: an export, a statement, or a folder of system files that comes again
from time to time. Only files with new bytes are stored; the record lists every
file handed over and says in which arrival its bytes are. Each one says which
period it covers, and missing months are found by that.

## source.yaml

```yaml
name: wechat
what: WeChat messages as wx history returns them
who: wechat triage                # who fetches it and gets asked when it breaks
kind: rows
every: 1d                         # somebody looks at least this often
quiet: 30h                        # rows: its longest normal silence, or none
zone: America/Los_Angeles         # its days and months are counted here, wherever you are
id: [local_id, timestamp]         # rows: what makes two rows the same item
time: timestamp                   # rows: when the item happened
from: 2025-01-01                  # optional: silences before this are not reported

explained:                        # one hole each; start and end as `check` prints them
  - {from: 2026-07-22T06:20-07:00, to: 2026-07-25T17:59-07:00, why: ...}
  - {from: 2026-10-01, to: 2026-10-31, why: ...}    # whole days, both included
  - {arrival: 5, why: ...}        # or one marked arrival that is right after all
void:                             # skipped by readers; delete the line to bring it back
  - {arrival: 3, why: ...}
changed:                          # needed when every or quiet grows, from moves later, or id, time, kind change
  - {what: quiet, from: 30h, to: 48h, on: 2027-02-01, why: ...}
```

An unknown field is an error.

## record.json

`arrival`, `source`, `put` (when it was stored), `taken` (when the data was
read at the source; earlier than `put` for a backfill), `declared` (the
declaration in force), `covers` (files: the period this claims), `failed`
(parts the collector could not read), `partial` (it did not look at everything),
`handed`, `kept`, `new_versions` (counts), `doubts` (why it was marked),
`set` (files: `path`, `modified`, `at`, `sha256`, `bytes`,
`shrunk`), `sums` (hash of `SHA256SUMS`),
`previous` (hash of the record before it).

## Rules a reader would otherwise have to know

- Two rows with the same `id` are one item. The one read last at the source
  (`taken`, then arrival number) is the current one.
- Void arrivals do not count, for reading or for holes.
- A row that is not valid JSON or lacks an `id` or `time` field is kept, marked
  in `doubts`, and its bytes are its identity.
- Two files with the same path are one file. The one read last is the current
  one. A file that is no longer at the source is still current.
- `covers` counts only when the arrival brought something new: the same
  statement handed over as another month does not fill that month.
- For files, a gap of more than a day between two periods is a hole. The last
  stretch may also last as long as `every`, because the statement of a month
  comes after the month.
- A file that comes back at less than half its size is kept and marked; readers
  get the version before it until `explained` names the arrival.
- `.DS_Store` is ignored everywhere. Empty lines are not rows.

`keep latest` applies all of this. Read through it, not around it.
