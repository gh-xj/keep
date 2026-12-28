# Anti-Patterns

Requests that sound reasonable and are refused. Cite by number.

## NO-1  Fetching
**Looks like:** `keep pull chats`, a login, a browser step, a retry.
**Why not:** each site breaks in its own way; a door that also fetches breaks
with all of them. **Instead:** the collector fetches, then calls `keep`.
`keep run -- COMMAND` is not fetching: it runs what is handed over on the command
line, once, and stores what it printed. `keep` knows no site, no login and no
retry; the caller fetches.

## NO-2  Deleting
**Looks like:** `rm`, retention, pruning old versions, compaction, dedupe by
removing. **Why not:** an original that expired at the source cannot be fetched
again, and a tool that can delete will one day delete the wrong thing.
**Instead:** declare the arrival void. A person deletes by hand only what must
not be on this disk at all, such as a credential, and says so in the same line.

## NO-3  Touching the content
**Looks like:** pretty-printing, re-encoding, sorting keys, unzipping, moving a
timestamp to another zone, splitting names out of a message, stripping a token.
**Why not:** after that it is no longer the original, and the difference shows
up years later. **Instead:** parse downstream from the kept bytes; strip
credentials in the collector, before the door.

## NO-4  An index, a cache or a query
**Looks like:** SQLite beside the files, `keep search`, a counter that saves a
re-read. **Why not:** a second truth, and it drifts. **Instead:** readers build
their own index from the originals and can throw it away. A full check without
one took 0.5 s for 175,566 rows and about 3 s for 2.8 GB (2026-12-26, files
probably already in memory). Reopened on 2026-12-26 for videos: at the 842 MB/s
measured on a USB disk, 1 TB takes 20 minutes. What is kept is only the day
each large file was last read, and it can be thrown away. Reopened again on
2026-12-27 for `ls`: at 8.6 GB in 25,000 files it took 40 s, so nobody asked it before
fetching something again. What is kept is the answer of the last check, for exactly
these files, with its date; `check` itself never reads it (INV-27).

## NO-5  Running by itself
**Looks like:** a daemon, a watcher, a schedule, a notification, any network
call. **Why not:** then something has to watch `keep`. **Instead:** an existing
daily check runs `keep check` and passes the failure on.

## NO-6  Skipping quietly
**Looks like:** ignoring an unknown file, `--force`, storing the good half,
exit 0 with a warning. **Why not:** this is the failure `keep` exists to stop.
**Instead:** whole or nothing, name what was not taken, exit non-zero.
`put --not-a-login FIELD=WHY` is not `--force`: it answers one refusal, for one
named field, with a written reason, for one hand-over, and it is not quiet: the
record keeps it and every `check` shows it. No other refusal has such a switch.
A field that is only named like a login, or a token that somebody wrote into a chat, is stored, and that is not quiet either: `put` warns, the
record has its name, and every `check` says it. It is no exit code, because nothing was left out.

## NO-7  Learning what is normal
**Looks like:** creating a source on first use, guessing the id field, working
out the usual rhythm from history. **Why not:** a source that has been broken
for months teaches that broken is normal. **Instead:** a person or an agent
declares it, with a reason.

## NO-8  Knowing a source by name
**Looks like:** `if source == "chats"`, a plugin per site. **Why not:** the
code would then age with every vendor. **Instead:** what differs between sources
is declared in their files. If it cannot be declared, it belongs in the collector.

## NO-9  Being the backup
**Looks like:** a second copy on another disk, a sync, a restore. **Why not:**
one door cannot also vouch for the building. **Instead:** backup copies the
folder like any other; `check` can be run on the copy to prove it is whole.

## NO-10  Turning the bell off
**Looks like:** `check --ignore`, a longer allowed silence because it is red,
one excuse that covers a whole source. **Why not:** it is the easiest way to
green, and afterwards the next break is silent too. **Instead:** fill the hole,
or explain that one hole with its dates. Loosening what a source declares needs
a date and a reason, and `check` keeps printing that it was loosened.
