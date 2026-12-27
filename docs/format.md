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

**files**: a set taken again from time to time, such as an export or a folder
of system files. Only files with new bytes are stored; the record lists the
whole set and says in which arrival the bytes of each file are.

## source.yaml

```yaml
name: wechat
what: WeChat messages as wx history returns them
who: wechat triage                # who fetches it and gets asked when it breaks
kind: rows
every: 1d                         # somebody looks at least this often
quiet: 30h                        # its longest normal silence, or none
zone: America/Los_Angeles         # times are printed in this zone, wherever you are
id: [local_id, timestamp]         # rows: what makes two rows the same item
time: timestamp                   # rows: when the item happened
from: 2025-01-01                  # optional: silences before this are not reported

explained:                        # one hole each; start and end as `check` prints them
  - {from: 2026-07-22T06:20-07:00, to: 2026-07-25T17:59-07:00, why: ...}
  - {arrival: 5, why: ...}        # or one marked arrival that is right after all
void:                             # skipped by readers; delete the line to bring it back
  - {arrival: 3, why: ...}
changed:                          # needed when every or quiet grows, or id, time, kind change
  - {what: quiet, from: 30h, to: 48h, on: 2027-02-01, why: ...}
```

An unknown field is an error.

## record.json

`arrival`, `source`, `put` (when it was stored), `taken` (when the data was
read at the source; earlier than `put` for a backfill), `declared` (the
declaration in force), `covers` (files: the period this set claims), `failed`
(parts the collector could not read), `partial` (it did not look at everything),
`handed`, `kept`, `new_versions` (counts), `doubts` (why it was marked),
`set` (files: `path`, `modified`, `at`, `sha256`, `bytes`), `sums` (hash of `SHA256SUMS`),
`previous` (hash of the record before it).

## Rules a reader would otherwise have to know

- Two rows with the same `id` are one item. The one read last at the source
  (`taken`, then arrival number) is the current one.
- Void arrivals do not count, for reading or for holes.
- A row that is not valid JSON or lacks an `id` or `time` field is kept, marked
  in `doubts`, and its bytes are its identity.
- `covers` counts only when the arrival brought something new: the same
  statement handed over as another month does not fill that month.
- A file set in which something came back at less than half its size is kept and
  marked; readers get the set before it until `explained` names the arrival.
- `.DS_Store` is ignored everywhere. Empty lines are not rows.

`keep latest` applies all of this. Read through it, not around it.
