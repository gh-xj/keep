---
name: keep
description: "Use when data from outside is to be stored for good (chat exports, statements, account exports, system records), when a collector script needs a place to write to, when asking what of such data exists or which days are missing, or when `keep check` reports a problem. Not for fetching or parsing data, and not for files xj wrote."
---

# keep

One door for data that comes in: stores it as it came, recognises what it has,
says what is missing. `keep --help` and `keep <verb> --help` are the reference;
`docs/format.md` in `~/github/gh-xj/keep` is the contract. This page holds only
what they do not say.

## Before you fetch something again

`keep ls` shows what is there. `keep latest SOURCE` lists it, `keep latest SOURCE
OBJECT` gives one chat or file. Never read `arrivals/` around `latest`: it alone
knows which version is current.

## Connecting a collector

1. Ask whoever runs the collector. Its own storing code goes away once `keep`
   has the data; otherwise there are two stores. Old files stay where they are.
2. One source is what falls silent together. Three phone numbers that must each
   ring alone are three sources; 300 chats of one app are one.
3. `keep declare`. Measure before you choose `--quiet`: the longest silence that
   was really normal, not a guess. For `--id`, count how often the fields repeat.
4. In the collector, at every run, also when there was nothing:
   - `keep put SOURCE FOLDER`, with what is new plus some overlap;
   - `--failed PART` for each part it could not read. Compare with the app's own
     list if it has one: `keep` cannot see one chat that goes missing;
   - `--nothing` when it looked and there was nothing.
   Pass the exit code on. 1 and 2: nothing was stored. 3: stored, look at it.
5. Break it once on purpose and see `keep check` ring. For that, set `KEEP_SOURCES`
   (a file) and `KEEP_ROOT` (a folder) to a scratch place; `KEEP_NOW` pretends it
   is another day.

## One thing worth keeping that belongs to no source

`keep put inbox FILE`, under a name that says what it is. Storage is cheap here
and xj wants it kept: when in doubt, put it in. When the third of its kind
arrives, declare a source for it.

## When check rings

Fill the hole if the data still exists (`put`, with `--taken` for an old
export). If it cannot be filled, `check` prints the line to add to
`source.yaml`; write the true reason. Moving `from` or raising `quiet` to
silence one hole hides the next one.
