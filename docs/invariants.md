# Invariants

What must stay true, each with the way to find out. No code exists yet
(2026-12-26): these are the tests the first version has to pass, and none has
been run. File names and field names are settled with the format, not here.

## On disk

**INV-1  Same bytes.** A stored file has the hash of the file handed over; a
stored row is byte for byte the line handed over, including key order, number
form and characters that are not valid UTF-8.
*Test:* odd files and odd JSON lines, compared by hash.

**INV-2  Nothing kept is changed.** Kept files are only created or appended to.
*Test:* the source has no truncate, no remove and no rename onto an existing
kept file; hashes of everything old are equal before and after every command.

**INV-3  A path survives.** Files from subfolders keep their relative path, and
two files with one name do not collide.
*Test:* a folder with `a/x` and `b/x`.

**INV-4  Whole or nothing.** Killed at any moment, an arrival is either complete
or not there, and what is left over does not block the next one.
*Test:* `kill -9` at random points, a full disk, two writers at once.

**INV-5  Every arrival leaves a record outside the thing itself.** A missing,
shortened, edited or extra file makes `check` fail, even when a whole arrival
folder is gone.
*Test:* do each of these to a copy.

**INV-6  Readable without `keep`.** *Test:* a script using only `ls`, `cat` and
`shasum` lists what a source holds and proves it whole.

## What it recognises

**INV-7  Again is free.** The same arrival twice stores no second copy, but
does record that somebody looked.
*Test:* run twice; also in another time zone, and in another order.

**INV-8  A change is a second version.** The same id with different content
keeps both, and the count of new versions is printed.
*Test:* an edited row; a nickname changed on every row of one person.

**INV-9  A set stays a set.** When one file of seven changed, a reader asking
for the latest gets all seven.
*Test:* that case. The prototype returned one.

## What it reports

**INV-10  Three silences, three messages.** `check` fails, and says which source,
which days and which of these it is: nobody looked for longer than declared; the
last look failed for some part; or the items themselves are silent for longer
than declared. The last is measured between neighbouring items over everything
kept, the final stretch ending at the last look, so a hole is found even when
every run succeeded and `check` itself missed a week.
*Test:* stop the collector; make one chat fail and the others pass; hand over
the same old data every day. Then the real case: over the WeChat rows since
2025-01-01, eight silences ring and no ordinary day does.

**INV-11  Late history fills its own hole and nothing else.** Rows with old
timestamps are stored where they belong. They close the silence they fall in and
do not make a source look alive today.
*Test:* backfill one of the holes; backfill a month that ended long ago.

**INV-12  One bad source never hides another.** `check` goes through all of
them, names each problem, then exits 1. A declared source whose folder is gone
is a problem, not an absence.

**INV-13  Nothing private is printed.** Output holds source names, dates, counts
and paths; never content, never the value of a credential.
*Test:* marked strings in the input, searched for in all output.

## At the door

**INV-14  Credentials do not get in.** An arrival with a login token, cookie or
password field is refused whole; the field is named, the value is not.
*Test:* one per kind, and a chat message that merely talks about a password,
which must be stored.

**INV-15  No private plain text in git.** A path inside a git work tree that is
neither encrypted nor ignored is refused. If git cannot answer, refuse.
*Test:* a new folder outside the encryption rules; a broken `git`.

**INV-16  Small and offline.** At most eight verbs; no network package; no
source named in the code.
*Test:* `--help`, the import list, a search for the declared source names.
