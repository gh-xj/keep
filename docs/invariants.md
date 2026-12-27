# Invariants

What must stay true, each with the way to find out. No code exists yet
(2026-12-26): these are the tests the first version has to pass, and none has
been run. They are tests of behaviour, on real folders; searching the source
code proves little. File and field names are settled with the format, not here.

## On disk

**INV-1  Same bytes.** A stored file has the hash of the file handed over; a
stored row is byte for byte the line handed over, including key order, number
form and characters that are not valid UTF-8.
*Test:* odd files and odd JSON lines, compared by hash.

**INV-2  Created once.** An arrival only creates new files, and they are
read-only from then on. This holds for rows that keep growing and for `keep`'s
own records too: there is no append to an existing file.
*Test:* hash, size and modification time of everything old are equal before and
after every command, including failed ones.

**INV-3  A path survives.** Files from subfolders keep their relative path, and
two files with one name do not collide.
*Test:* a folder with `a/x` and `b/x`.

**INV-4  Whole or nothing.** Killed at any moment, an arrival is either complete
or not there, and what is left over does not block the next one. Two writers at
once both end up whole.
*Test:* `kill -9` at random points, a full disk, two writers.

**INV-5  Accidents show.** Each arrival has a record of its files and hashes. A
missing, shortened, edited or extra file makes `check` fail, also when a whole
arrival is gone, and also when somebody stored a file there without `keep`.
This guards against accidents, not intent: the records are on the same disk, and
whoever changes both is not caught.
*Test:* do each of these to a copy.

**INV-6  Readable without `keep`.** *Test:* a script using only `ls`, `cat` and
`shasum` lists what a source holds and proves it whole.

## What it recognises

**INV-7  Again is free.** The same arrival twice stores no second copy, but
does record that somebody looked.
*Test:* run twice; also in another time zone, and in another order.

**INV-8  A change is a second version.** The same item with different content
keeps both, and the count of new versions is printed.
*Test:* an edited row; a nickname changed on every row of one person.

**INV-9  A set stays a set.** When one file of seven changed, a reader asking
for the latest gets all seven.
*Test:* that case. The prototype returned one.

**INV-10  Void is reversible.** A void arrival is skipped by readers and by the
search for holes; without the line everything is as before.
*Test:* add the line, remove it, compare.

## What it reports

**INV-11  Three silences, three messages.** `check` fails, and says which source,
which days and which of these it is: nobody looked for longer than declared; the
last look failed for some part, and how many parts; or the items themselves are
silent for longer than declared. The last is measured between neighbouring items
over everything kept, the final stretch ending at the last look, so a hole is
found even when every run succeeded and `check` itself missed a week.
*Test:* stop the collector; make one chat fail and the others pass; hand over
the same old data every day. Then the real case: over the WeChat rows since
2025-01-01, eight silences ring and no ordinary day does.

**INV-12  Late history fills its own hole and nothing else.** Rows with old
timestamps close the silence they fall in and do not make a source look alive
today.
*Test:* backfill one of the holes; backfill a month that ended long ago.

**INV-13  Green cannot be bought.** An explanation covers one hole with a start
and an end. A declaration looser than the one recorded with an earlier arrival
fails `check` until it carries a date and a reason, and is printed after that.
*Test:* double the allowed silence; explain one hole and open a second.

**INV-14  One bad source never hides another.** `check` goes through all of
them, names each problem, then exits 1. A declared source whose folder is gone
is a problem, not an absence.

**INV-15  Nothing private is printed.** Output holds source names, dates, counts
and arrival numbers. File names often carry a person's name, so they are not
printed; the one path printed is the folder a reader asked for.
*Test:* marked strings in content and in file names, searched for in all output.

## At the door

**INV-16  Listed credential fields are refused.** An arrival with a field on the
list (token, cookie, password and the like) is refused whole; the field is
named, the value is not. A field with another name, or a token pasted into the
text of a chat, gets through: the list lowers the risk and proves nothing.
*Test:* one per listed field, and a chat message that merely talks about a
password, which must be stored.

**INV-17  No private plain text in git.** A path inside a git work tree that is
neither encrypted nor ignored is refused, and `check` looks again every time,
because the rules can change after the file is stored. If git cannot answer,
that is a failure.
*Test:* a new folder outside the encryption rules; rules removed afterwards; a
broken `git`.

**INV-18  Offline and nameless.** No network package is linked in, and no source
is named in the code.
*Test:* the import list; a search for the declared source names.
