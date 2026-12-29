# What is on disk

This is the contract. Any program may read it; only `keep` creates files in it,
and only a person or an agent edits `source.yaml` and `config.yaml`.

```
~/.config/keep/sources.yaml            name: folder, one line per source; and look-in
~/.config/keep/computer                one line for each machine: its number, an id, a hash of its hardware
<folder>/source.yaml                   what the source declares; edited by hand
<folder>/arrivals/000007/record.json   what this arrival was
<folder>/arrivals/000007/SHA256SUMS    the files below, for `shasum -a 256 -c`
<folder>/arrivals/000007/files/...     the bytes that were new
<folder>/arrivals/000007/seen/...      rows: which kept lines were handed over again
<folder>/arrivals/000007/saw.txt       which names came to the source or left it, see below
<folder>/.last                         number and record hash of the newest arrival
<at>/arrivals/NUMBER/files/...         large files of a project, see below; <at>/source names it
<at>/.incoming/NUMBER-HEX/             where a put builds them; HEX stands for the project
<at>/.incoming/NUMBER-HEX.of           what that put built, until its arrival is in place
<at>/.incoming/source-HEX              <at>/source while it is built; it stays when a put is killed just then
<at>/left-NUMBER-TIME/                 what a killed put had left under NUMBER; no arrival of the project speaks of it

<project>/.keep/config.yaml            a source that a project carries: its rules, edited by hand
<project>/.keep/.gitignore             written by keep
<project>/.keep/README.md              written by keep: what this is, and how to read it without keep
<project>/.keep/arrivals/4170000012/   as above; see "A project's own .keep" for the number
<project>/.keep/.last-4170             as .last, one for each computer, with that computer's id
<project>/.keep/.last-1000             the same for what was moved in, written by whoever moved it: NUMBER HASH-OF-RECORD

~/.local/state/keep/read-<name>        when each large file was last read; can be thrown away
~/.local/state/keep/check-<name>       what the last check found, for `ls`; can be thrown away
~/.local/state/keep/unread-<name>      since when each file of a project could not be read
~/.local/state/keep/incoming-<hex>/    where an arrival of a project is built
```

`KEEP_SOURCES` (a file) and `KEEP_ROOT` (a folder) put the list and the default
folder elsewhere, for trying things out; what is under `~/.local/state/keep` then goes
into `state/` beside that list. `KEEP_NOW` pretends it is another moment.

An arrival is one folder. It is built under `<folder>/.incoming/` and moved into
place with one rename, so it is there whole or not at all. An arrival of a project is
built in `incoming-<hex>` of the state folder, so that half of one is never synced;
only where that is on another disk, under `.keep/.incoming/`. Numbers go up by one,
so a missing arrival shows. Files are read-only, and nothing in `arrivals/` is
opened for writing again. `.last` (in a project `.last-NNNN`) is what `keep`
rewrites in the folder: nothing after the newest arrival vouches for it, so without it its
loss would not show. It is written just before the arrival is moved into place;
after a kill in between, the arrival is still where it was built, so an interrupted put is not taken for a
loss. A whole folder put back from an old copy looks fine: nothing outside it
remembers. The folder may sit on any disk; the default is
`~/.local/share/keep/<name>`; a source kept elsewhere has a link there, so that a
line lost from `sources.yaml` is noticed.

## sources.yaml

```yaml
bank: /Volumes/disk/keep/bank
trips: ~/projects/trips/.keep
house: {folder: ~/projects/house/.keep, large: /Volumes/other/house}
look-in: [~/projects]
```

A path may begin with `~`, the home folder of this computer. One that is not whole starts
from the folder of `sources.yaml`, not from the current folder. A project can be written as
`{folder: ..., large: ...}`: `large` is where this computer has its large files, in place of
`large: at` of the project, or `none` when it has none of them. When a project gets another
name in its `config.yaml`, as through git, nothing is stored or read by either name until the
new one is written in the place of the old one in its line here, by hand, and the rest of the
line stays; `check` and `declare --here` say so. `look-in` is no source:
below each of its folders `check` and `ls` look for every `.keep` with a `config.yaml`, and
report one that the list does not have (`not-listed`), and a folder they cannot look into
(`unreadable`). `.git` and `node_modules` are passed over.

The list is edited by hand too, and `keep declare` adds one line at its end: what stands there stays as it was written,
comments too. Only a list that is written whole between `{` and `}` takes no line behind it; one without a comment is then written anew, and for one with a comment `declare` gives the line to add by hand,
inside the braces and behind a comma. A `put` into a project that is not on such a list stores all the same, and gives that line in a note.

## A project's own .keep

A folder `.keep` with `config.yaml` in it is a source of files that goes where the project
goes. `keep declare NAME --here --what ... --who ...` makes one in the current folder; `put`
never does.

```yaml
name: trips                       # the name in citations
what: pages the plans rest on
who: me                           # who looks after it; nobody is taken for having stored something by it: --by, or KEEP_BY set once
zone: America/Los_Angeles
was: [notes/trips]                # optional: the SOURCE/FOLDER this had before
large: {over: 50MB, at: /Volumes/disk/keep/trips}   # optional; MB or GB
closed: the repository is public  # optional: why nothing may be stored here; every put is refused
```

`declare` writes the zone of this computer, or `--zone`. Without the line each computer counts days in its own, so one day
in `covers` or `explained` is another stretch of time on the next; `check` notes that, with the line to add. When the `.keep`
is there already, `declare --here` changes no rule, and exits 1 when it was given another one.

`kind` is `files` and `every` is `none` unless written; rows, such as chats, belong into a
source outside of a project. The fields of `source.yaml` for files (`every`, `due`, `quiet`,
`explained`, `void`, `changed`, `from`) work here too; `stays` does not.

**A new computer.** The `.keep` that one stands in counts also when the list does not have it:
`check`, `latest` and `ls` work there, and `--under NAME:TASK` finds it; `check` notes that from another folder nobody sees it. The first `put` or
`add` that stores puts it on the list, as `keep declare --here` does, or says what to write there by hand. A refusal and
`--dry-run` write nothing. No two sources of one computer have one name.

**git work trees.** `git worktree remove` deletes what git ignores, and git ignores the
originals. So the `.keep` of a project is the one of its main checkout: in a linked work tree
`put`, `add` and `declare` use that one. When the main checkout has no such `config.yaml`, or
there is no main checkout (a bare repository), or git's files cannot say which it is, nothing
is stored or declared.

A **submodule** is emptied by `git submodule deinit`, with what git ignores in it. So no project is declared
in one: declare the project around it. One that came with a `.keep` goes on, and `check` has a note on it.
A repository that lies apart from its checkout (`git init --separate-git-dir`) does not say where that is:
declare the project once in the main checkout, and work trees find it by the list.
In a work tree whose main checkout cannot be found, only what is named and on the list is stored:
`--under PROJECT:FOLDER`, `add PROJECT:FOLDER`, or a source by its name.

A folder `.keep` without `config.yaml` has not come here whole, or lost it. From inside, `put`
and `add` refuse (exit 4), or what belongs to that project would go to another one; `check`
reports it.

**Where something goes.** A task is always said whole, `--under PROJECT:TASK` (or
`PROJECT/TASK`), from any folder. Every project counts its own tasks, so a number alone
(`W-0040`, `failed/W-0040`) with no source named is never stored: exit 2, and the answer
has the lines to copy, the project of the current folder marked `(here)`. What stands before a
colon is always the name of a project, whatever its capitals and the spaces around it, and one
that is not there is refused; before a slash it is one when there is such a project, or a task
follows. A source that is
named says whose it is: `keep put trips FILE --under W-0040`. Named beside a source that is no project,
`PROJECT:FOLDER` with a project known here is refused (exit 2), and `PROJECT/TASK` is a folder of that source,
with a note; only a name that no project here has may stand before a colon there. With no number to say, the
nearest `.keep` above the current folder, links followed, gives the source: `--under firms` is
a folder of it, and `--under .` is no folder. With no `--under` at all, files are not put into
a project. Nothing is worked out from a branch, a path or what another project holds. A new
folder is said, so that a wrong number shows, and so is a folder that is there already and differs
only in capitals, `-`, `_` or blanks (`w0040`); nothing is put there instead.

`keep add` takes the folder as its first word, said the same way: `keep add trips:W-0040 FILE`, and
`.` is no folder. A source that is not the project here is named with `--source`. It says the folder
every time. It takes no `--covers`, so a source with periods or with rows takes `put`.

**was.** After a folder of a source has moved into a project (`was: [notes/trips]`),
`keep put notes --under trips/TASK` stores into the project and says so, in whatever capitals `trips` is
typed there: a folder before a task is read as the name of a project is. So where the old folder has a capital
letter of its own (`was: [notes/Trips]`), that command is refused with the line to say, as is anything else that
would go below the old folder in `notes`, such as `--name trips/...` or a task in other capitals
(`trips/w-0040`). An old citation is opened in the project by the
`was` of a member in `record.json` (below), or by the `was` of `config.yaml` when the project
has those bytes under the rest of the name. Asked by the old name, `latest` and `diff` go on
answering from `notes`, and note it when the project has another version under the rest of the name;
`check --refs-in` says when that one is newer. `latest` also says how many files only the project has. Where a file
is in the project says the `was` of that very member. For its neighbours, what was moved out of the same old folder decides, then what was
moved out of the folder above, and at last the line in `config.yaml`. One file that has another place by itself says nothing of the
others. When this leaves several places, or two projects have the same `was` and the records do not say whose the folder is, `put` and `add`
store nothing (exit 2) and give the line to copy for each, and `latest` says that it may be there. So they do when a project without a line has records of that
very folder or file, and the one with the line for the folder above has none. Without a line in `config.yaml` the
`was` of the members counts for reading only, and what is stored under the old name stays in `notes`. A project
that cannot be read, or not whole, stops none of this; `latest`, `diff` and `check --refs-in` note it, and `put` and `add` into a folder of a source
store there and exit 3. What moved is then read from a `config.yaml` with a mistake in it, or from the records.

**Moving old arrivals in by hand.** There is no command for it, and it is not needed for citations: they open from
the old source as long as that is on the list. A source that has to go on ringing when nobody looks stays where it is
(step 5). To take the originals along:

1. `keep declare NAME --here --zone ZONE`, with the zone of the old source, and `was: [notes/trips]` in `config.yaml`, with an older name of that
   source beside it (`[notes/trips, research/trips]`). From then on nothing new goes into the old folder. Had the files no folder in common
   (`notes/W-1/a.txt`), `was:` cannot say it: then give each member of `set` its old name in step 3, `"was": "notes/W-1/a.txt"`, and store nothing more in the old source.
2. Copy each arrival that has a file of that folder, or a line in `saw.txt` (`cp -Rp`), in the old order, to `.keep/arrivals/1000000001`, `1000000002`
   and so on (make `arrivals` first), without a gap, behind what was moved in before. Void ones, and those that brought no new bytes, come too; of a whole
   source all, also those of `--nothing` and `--failed`, which have no file. Never make one of
   two: `covers` from the first to the last hides a month between them. Write down which number became which.
3. In each new `record.json` (`chmod u+w` what you change, and `a-w` when done): `arrival`; `format: 2`; in `set` only what is of that folder, with `path` as it is called
   now (`trips/W-1/a.txt` is `W-1/a.txt`, `failed/trips/W-1/a.txt` is `failed/W-1/a.txt`); the number at the beginning of each `at`; the same
   for `path` and `at` of `script` in `run`. Where two sources have one name for two files, change one `path`: the file behind would be the current one, however old.
   Leave `put` and `taken`: with the day of the move, an old version comes out as newer than what the project stored before.
4. What lies in `files/` keeps its place, the old folder in its path too; `at` says where. Files of other folders that no `at` names: delete them from the copy, with
   their lines in `SHA256SUMS`, or git gets their names here, and `check` says nothing. When an `at` names an arrival that
   does not come along, copy that file into this one and add its line to `SHA256SUMS`. A `saw.txt` is on that
   list too: without it `check` says `files missing`. Take the old folder off its names, and out of `of` in `looks`, leave out the lines of
   other folders, then mend its line. The hash of the finished `SHA256SUMS` goes into `sums`.
5. In `config.yaml`: the lines under `void`, `explained` and `changed`, with the new numbers. A forgotten `void` brings a wrong arrival back, and
   nothing rings unless it was marked. The records say which `every` and `due` were in force, and a project has none: `check` rings, and gives the
   two lines for `changed`. For days of `--nothing` add `{what: quiet, from: 3d, to: none, on: TODAY, why: "..."}` yourself, with the old `quiet`; do not explain them one by one.
   After that nobody hears of a look that is late or of a month missing at the end; one missing in between still rings. Keeping
   the old `every` or `due` keeps that, but then `add` is refused, and only `put --covers` stores. The periods of two sources in one project count together: one fills a hole of the other.
6. When all else in the records is right, from the first on: `previous` is the SHA-256 of the `record.json` before it as it is now; the very first
   has none. Then, in `.keep`: `echo 1000000008 $(shasum -a 256 arrivals/1000000008/record.json | cut -c1-64) > .last-1000`, with the last number.
7. `keep check NAME` has to exit 0, and `keep latest NAME` has to list what `keep latest notes trips/` and `keep latest notes failed/trips/` do.
   Neither sees an arrival that you forgot, nor a changed time. These do, in bash or zsh, in `.keep`; the first has to print nothing, the second only
   the arrivals (`put`, `taken`) that you left behind on purpose, the third nothing: it finds a file that fell out of a `set` (`put`, hash). Of a whole source, leave out `(failed/)?trips/`.

   ```sh
   OLD=~/.local/share/keep/notes
   comm -23 <(cat "$OLD"/arrivals/*/SHA256SUMS | grep -E ' files/(failed/)?trips/' | sort) <(cat arrivals/*/SHA256SUMS | sort)
   comm -23 <(jq -r '[.put, .taken] | @tsv' "$OLD"/arrivals/*/record.json | sort) <(jq -r '[.put, .taken] | @tsv' arrivals/*/record.json | sort)
   comm -23 <(jq -r '.put as $p | .set[]? | select(.path | test("^(failed/)?trips/")) | [$p, .sha256] | @tsv' "$OLD"/arrivals/*/record.json | sort) \
     <(jq -r '.put as $p | .set[]? | [$p, .sha256] | @tsv' arrivals/*/record.json | sort)
   ```

   Then commit: `git add .keep`.

**Numbers per computer.** An arrival of a project has a number of ten digits: four for the
computer, six for its own count. `4170000012` is the 12th of computer 4170. The digits are
drawn at its first put into a project, none that the project has seen, and are kept in
`computer` beside `sources.yaml`, one line for each machine, so that a copy of that folder on
another machine draws its own. When another computer turns out to have the same digits, this
one draws new ones; what it stored stays under the old. So two computers never write to one
place, and a missing number of one still shows. `1000` is no computer: behind it stands what
was moved into the project from another source, in the order it had there. `latest --since` is
refused in a project: one number cannot say what is new of several.

**Several computers.** Each arrival comes after all that had been seen when it was stored: the
earlier ones of its own computer, and what its `after` names, with everything before that. Only
where neither computer saw the other does the clock decide, then the number; there two clocks
that differ can decide which version is current by as much as they differ. Records without `after`, from
before 0.6.0, are put in order by the clock alone: if one was wrong, an older version can show as the
newest, and `check` does not see it; void the arrival with the wrong clock. As everywhere, an
arrival with `--taken` goes where its time puts it.
What another computer stored may be here only in part. For 24 hours it is passed over: `check`
says `not here whole yet: N arrivals of another computer`, and a citation that needs one
cannot be checked now (exit 4). After that what is missing is lost, and `check` rings. The same goes for a
number that `after` in another record names, counted from when that record came. A lost number is never
given again. What was moved in
(1000) is lost at once, and a changed record of it rings at once. `keep` never writes `.last-1000`: when that is
gone, damaged or behind, `check` rings and gives the line to write it again. It is only a note while the newest
of these arrivals came less than 24 hours ago, because that file may still be on its way, while the file is only in the
cloud, and when a later record names that arrival in `after`. When no arrival is here whole, as after `git clone`, `check` exits 4. What is
missing or damaged of another computer blocks nothing: `latest` and `diff` answer, and say that
something newer may have been stored there. What this computer stored itself is lost at once,
and then `latest` refuses. Bytes that only another computer has stored are stored again here.
A second copy of `config.yaml` that a sync leaves behind is reported (`foreign`), as is anything
else in `.keep` that `keep` did not put there, also a folder of notes: git would not have it, and what nobody
knows may be an original that was stored by hand. Notes on a `.keep` go into its `README.md`, which `keep` writes only when
there is none, or into the folder around it. Only `.DS_Store` and `._*` are passed over.

**git.** The `.gitignore` of `.keep` leaves everything out but `config.yaml`, `README.md`, itself
and each `SHA256SUMS`. So git has the rules, the names of the files and their hashes. The originals
and `record.json` (command lines, notes, addresses, paths) stay out. Who has only git sees what is
missing. A file of `files/` or a `record.json` that git would hold is refused and reported
(`plain-in-git`). `keep declare --here` writes a `.gitignore` again that is lost, or that git says lets one of those in, and
then names the lines that are gone with it. Lines added by hand to one that keeps them out stay as they are.
A `.gitignore` takes out nothing that git has already: after `git add -f`, `check` names the command that does.
`git clean -x` deletes the originals: back up the folder like any other. So does `git clean -fd`, run twice, as long as
`.gitignore` is not in git: the first run deletes that, and every `SHA256SUMS` that is not in git yet. `keep declare --here`
says what to commit; `check` has a note, no problem, when such a list is older than 24 hours, and the line that adds them. For a
`SHA256SUMS` that is gone it gives the line that writes it again from the files.
When `.git` is a file that names a folder which is not on this computer, as in a synced folder whose
repository is on another one, git cannot be asked. Then that `.gitignore` answers: stored is only when it is
byte for byte as `keep` writes it, with no other `.gitignore` in `arrivals/`, and a note says so; `keep declare --here`
writes any other again there. Commit on the computer that has the repository.

**Too large for the project.** With `large`, a file above `over` is stored below `at`, as
`<at>/arrivals/NUMBER/files/...`, and a link stands at its place in the project. Its member in
`record.json` has `outside: true` and no path: `config.yaml`, or `large` in `sources.yaml`,
says where it is, and the link is only a convenience. `check` notes a link that leads elsewhere;
`keep declare --here` makes the links again, each one when its file is where the rules say, and none of a void arrival. While it is not, as after
`at` got another folder and the files were not brought there, the link stays as it is and `check` says
where the files still are. The folder `at` has to be there: `keep` does not
make it, because an empty mount point looks the same. For the same reason a `put` of a large file
is refused when the arrivals of the project speak of large files and the folder has none of them
and no `source`: it is not the folder that they are in. It serves one project, named in
`<at>/source`, because each project counts its arrivals by itself. That file is built as `<at>/.incoming/source-HEX` and gets
its name by a hard link, which takes no name that is taken: it is there whole or not at all, and a `put` that is killed just then
leaves the `source-HEX`, which holds the name and nothing else. An empty `source` is what a `put` left that was killed between
making the file and writing the name into it: one of a `keep` before 0.13.0, or one on a disk without hard links, as FAT32 and
exFAT, where it is still made in that way. For a minute the next `put` of a large file is refused, since another one may be writing
it just then. After that the folder counts as one without the file: what is in it says whether the project may store there, and then
the empty file is moved into `.incoming/` and looked at once more. If it is empty there too, it is deleted and a new one is placed;
if it has a name after all, it is put back and the `put` is refused. When the project gets another name, the new one is
written into that file by hand: until then a `put` of a large file is refused and says so. A copy of a project that is on the
list by the old name needs a folder of its own instead, and is told that. A `put` of a large file is refused,
with `--dry-run` too, when `at` is named for another project, is the folder of a source, has large files under the number that
comes next which no killed `put` of this project left there, or has only large files that no arrival of this project speaks of: two projects can have one name, and a small arrival of
its own under the number of such files does not make them its own. While it is not there, or when nothing says where it is, `put` refuses such a
file and stores nothing. A folder `at` that was deleted from a disk that is there is a loss,
not "not read".

A `put` builds the large files in `<at>/.incoming/NUMBER-HEX/` and writes `NUMBER-HEX.of` beside that: its `previous`, the
`.keep`, and a line for each file that it built, as in `SHA256SUMS`. One rename then moves the folder to
`<at>/arrivals/NUMBER`, the arrival goes into the project, and the `.of` is removed. When a `put` is killed between the two, the
next one of that project that has a large file finds files under its number and no arrival for them. They are what the killed
one left when they are exactly the files of the `.of`, byte for byte, and they are read once to see that. Then they are moved to
`<at>/left-NUMBER-TIME/`, and the `put` says so at once, before it copies its own files, and once more when it is refused after
that; later only a note of `check` names that folder, for as long as it stands in `at`. No arrival of the project speaks of
`left-NUMBER-TIME/`: keep it or delete it. It stays on that disk and takes its room: where the disk has no room for the files
twice, the `put` is refused, `no space left on device`, each time, until that folder is deleted or moved to another disk. In any
other case the files under the number are somebody else's, and the `put` is
refused and says what to do. None of this goes by an inode, so it is the same on FAT32 and exFAT; what macOS writes beside every
file there, `._NAME`, is passed over, and so is `.DS_Store`, up to 1 MB each.
A `.of` goes with its folder, which stands beside it or under its number. One whose files are nowhere is removed by the next
`put` that puts large files under that number. A `keep` before 0.13.0 does not do that: when a second project of the same name
and computer number stores the very same bytes with it, after what was left was taken away by hand, they are taken for what was
left and moved to `left-NUMBER-TIME/`, and `check` of that project says that they are missing, unless the `put` that moved them
stored the same bytes there again. The same happens with this release when the folder `NUMBER-HEX` of a killed `put` was deleted
from `.incoming/` by hand and its `.of` stayed: a `.of` without its folder says that the files under its number are the ones that
it lists, left there by that `put`, and the second project may have stored the very same bytes there since. So where two such
projects store into one `at`, see that `check` is fine in both before deleting a `left-NUMBER-TIME/`; the `put` says so each time.
What a killed `put` left stays where it is when no `put` of that project has a large file for that number again, as after a
small arrival took the number or the project got another `at`: a folder `NUMBER-HEX` in `.incoming/`, or the files under
`arrivals/NUMBER`, and the `.of`. No arrival speaks of them. `check` notes them each time, and a `left-NUMBER-TIME/` too, with
their names and where they are, and exits 0. It does not say whose they are, because it cannot: where another project of the same
name and computer number stores into this `at`, its files stand under `arrivals/` like these, and `check` of each project notes the
files of the other. Under a number of another computer it notes nothing: those can be finished files of this project, whose list git
has not brought yet. The folder in `.incoming/` can be deleted by hand, always together with its `.of`, while no `put` is running. The files
under `arrivals/NUMBER` can be moved out of there, and their `.of` deleted after that, not before: it is what says that they are
this project's. Without it, and with no other large file of the project in the folder, they are taken for another project's, and a
`put` of a large file is refused until they are moved out.

## Not read

Only below `/Volumes/` can a disk be away. If the folder `at` is missing anywhere else, its files are lost,
and `check` rings; so it does on Linux while a disk under `/mnt` is not mounted. A disk that is off there leaves
its mount point behind, an empty folder: `put` stores no large file into it as long as the project has large
files and none of them is in it, and says what to do. The first large file of a project has nothing to go by. Files stored outside, and no
`large:` line any more, are a problem too, unless the list of this computer says `large: none`. git must not
hold the files in `at` either.

A file is **not read** when the disk of its large files is not attached, when those are on a
disk of another computer (`large: none`), or when it is only in the cloud (macOS says so of a
file of Dropbox that is online-only). The same goes for an arrival whose
`record.json` or `SHA256SUMS` is only in the cloud, in a program that may not fetch it; its
files are looked at as far as the other of the two, or a later arrival, says what they are, and
what is lost or changed rings. Where neither can be read, nor a later arrival says anything, `check` says how many files it
could compare with nothing. That is neither good nor lost. A plain `check` says it in
one line per source, `not read: N files (why)`, adds `the rest is ok` when nothing else is
wrong, and exits 0. It downloads nothing to look; `check --full` reads what is in the cloud,
and so downloads it. In a project, a file that could not be read for more than 31 days, and in
any source such a record, is a
problem (`not-read`, exit 1); what is on a disk of another computer never is. A citation, or
`latest`, that needs such a file exits 4: it cannot be checked now. A whole source on a disk
that is not attached is `not-attached`, as before.

## Two kinds of source

**rows**: things that keep growing, such as chats. Handed over as one
`<object>.jsonl` per object (a chat, an account), one JSON object per line. Only
lines not kept yet are stored, byte for byte, in `files/<object>.jsonl` of the
new arrival. By hand, one chat is `cat arrivals/*/files/<object>.jsonl`.
`seen/<object>.txt` holds the first 16 characters of the SHA-256 of every kept
line that was handed over again, one per line: 17 bytes a row. It says which
version the source gave last, and what remains when an earlier arrival is void.
When one item came twice in different words, it lists the whole hand-over in its
order, new lines too: the last one is the current one.
Hand over what is new plus some overlap, not everything every day.

**files**: an export, a statement, or a folder of system files that comes again
from time to time. Only files with new bytes are stored; the record lists every
file handed over and says in which arrival its bytes are. Each one says which
period it covers (or `none`), and missing months are found by that. A source with
`every: none` expects nothing, so there it can be left out.

## source.yaml

The same fields are in the `config.yaml` of a project, which has some of its own (above).
An older `keep` calls a file with a field or a value that it does not know invalid, stores nothing there and exits 4.

```yaml
name: chats
what: chat messages, as the exporter returns them
who: chat-collector               # who fetches it and gets asked when it breaks
kind: rows
every: 1d                         # somebody looks at least this often
due: 45d                          # files, optional: how long after a period ends the next one may take to arrive
quiet: 30h                        # rows: its longest normal silence, or none; files, optional: for how long "nothing" may stand for its period
zone: America/Los_Angeles         # its days and months are counted here, wherever you are
id: [local_id, timestamp]         # rows: what makes two rows the same item
time: timestamp                   # rows: when the item happened
from: 2025-01-01                  # optional: silences before this are not reported
stays: here                       # optional: nothing of it may go into a project; or only-here

explained:                        # one hole each; start and end as `check` prints them
  - {from: 2026-07-22T06:20-07:00, to: 2026-07-25T17:59-07:00, why: "..."}
  - {from: 2026-10-01, to: 2026-10-31, why: "..."}    # whole days, both included
  - {arrival: 5, why: "..."}        # or one marked arrival that is right after all
void:                             # skipped by readers; delete the line to bring it back
  - {arrival: 3, why: "..."}
changed:                          # needed when every, due or quiet grows, from moves later, or id or time change;
                                  # from: what it was; on: the day it holds from, so earlier holes stay
  - {what: quiet, from: 30h, to: 48h, on: 2027-02-01, why: "..."}    # files that had no quiet: from: none
```

A reason stands in quotes, as `check` prints the line: without them one that has `, ` or `: ` in it is read as more fields, and then the file cannot be read at all (exit 4).
Between the quotes two characters must not stand as they are: write `\"` for a `"`, which would end the reason, and `\\` for a `\`, which makes
another character of what follows it, or a file that cannot be read: `why: "the bank said \"cut\", see C:\\new"`.
In a project these lines go into git: a made-up login quoted in a `why` can stop the commit, and then the allow list of that scanner is the place to say so.

An unknown field is an error, and so are a second `---` document and a line for an
arrival that does not exist. `kind` cannot change; declare a new source.
The number of an arrival is decimal, as it is written: `12`, `000012` and `"000012"` are the same, and anything but digits (`0o14`, `12.0`)
is an error. A `keep` before 0.13.0 takes `000012` for 10 and refuses the file for a number in quotes (exit 4), so where one still reads the file, leave out the zeros and the quotes.

With `stays: here`, a `put` or `add` into any project is refused for a file that lies in this
source's folder, and for one of 64 bytes or more with the same bytes as a file kept in it. With
`stays: only-here` the same, and it is to go into no second copy either: `keep` makes none, and
`ls --json` says it in `stays` for whatever does.

A source outside of projects whose declaration cannot be read may have that line. What is kept in it is refused then
too, exit 4; all else is stored. When its hashes cannot be read either, or not all of them, as with a disk that is not
attached, nobody can tell: it is stored, exit 3, and the answer names the source (`not_compared_with` in the `--json` of `put` and `add`).
So a copy of a private file, handed over from another place while its source is away, does get into the project.

The record says it too, in `not_compared_with`: for each such source its name (`source`), `why` it could not be read, and `rows`
when a line of what was handed over is a JSON object, so may be a row, or that could not be read. `check` lists these arrivals, one
note for each source, exit 0, and as soon as that source can be read again it compares, by the hashes that are there; no kept file is read for it:

- No match, and that source has an arrival from before the one in question: nothing is said any more. While the source is away again, the note is back; a record is never written again.
- A match with a source that has `stays`: a problem (`marked`, exit 1) with the name of the file. A line for that arrival under `void` or
  `explained` makes it a note, which stays: void takes nothing off the disk, and whoever shares the project has to know. After
  void, the note ends when the bytes are gone too. `keep` deletes nothing, and the copy in the project can be the only one.
- `rows`, and that source has rows: hashes of files say nothing about lines, so the note stays. The same `put`, with a copy of the files and `--dry-run`, compares them.
- The source of that name has nothing from before, as when it was lost and declared again: it may be another one, and nothing was compared. The note stays.
- Its declaration cannot be read and it has the same bytes: the note stays, and says so. `put` refuses that file then.
- The source is not in the list any more: the note stays.
- Stored on another computer: only that one compares, because a source of the same name can be another one here. Here the note stays.

What nobody can compare any more ends with a line under `explained`, or `void`, for each arrival. A line under `explained` holds for all that is said
of an arrival: one that was written because it is `marked` for something else ends this note too.

The script of a command is asked like a file. For a rows source each line of what is handed over
that is a whole row is compared too, with the rows kept there.

**What this does not catch.** Whole files and whole lines are compared. Text that was changed on
the way (by `jq`, or copied by hand) cannot be recognised, and neither can what was never stored
there.

## record.json

`arrival`, `source`, `put` (when it was stored), `taken` (when the data was
read at the source; earlier than `put` for a backfill; `--taken` with only a day
means the end of it, and `--taken file` the time of the newest file handed over), `taken_from` (`file` with `--taken file`: nobody
said when it was read, and each file goes by its own `modified`, also where versions are put in order; a keep
before 0.6.2 goes by `taken` alone, so two computers can name different versions as the newest until both have 0.6.2), `declared` (the
declaration in force), `covers` (files: the period this claims), `nothing`
(`put --nothing` was said; `check` counts it only where `declared` has `quiet`), `failed`
(parts the collector could not read), `partial` (it did not look at everything;
such an arrival is no look and fills no period or silence, but its data is kept
and read; when every part has been read, one put without it, `--nothing` if all is
in, says so), `folders` (files: the folders handed over, also empty ones),
`handed`, `kept`, `new_versions` (counts; the same bytes again are a look all the same),
`doubts` (why it was marked: `code` and `count`),
`set` (files: `path`, `modified`, `at`, `sha256`, `bytes`,
`shrunk`), `sums` (hash of `SHA256SUMS`),
`previous` (hash of the record before it), `after` (in a project: the number of the newest
arrival of each other computer that was here whole), `not_compared_with` (in a project, since 0.12.0: sources that could not be read
and may have files that must stay out of it, see `stays` above). Before 0.6.2 `--taken file` left no `taken_from`; where
`taken` is the very time of one of the files, `latest` says `perhaps file`. A member of `set` in a project can have `outside`
(too large, see above) and `was`, the `SOURCE/NAME` it was cited by before it moved in: a
citation of that name is opened here, also on a computer that never had that source.

The codes of `doubts` are `shrunk`, `emptied`, `period-taken`, `old-parts`, `unreadable-rows`,
`future-rows` and `id-twice`. A record from before 0.6.0 has a sentence in `what` instead,
and is read the same.

`format` says how to read a record: 1, and 2 in a project, whose numbers have a computer in
them. A record with a higher one is from a newer `keep` and nothing in it is guessed at:
`check` says `newer-format` and exits 4, and `latest`, `diff`, `put` and `add` on that source
exit 4. References to other arrivals still open.

Since 0.3.0 it also says where things came from, because nobody can find that out
later: `program` (name and version), `machine`, `by` (`--by`,
`$KEEP_BY`), `notes` (`--note key=value`; use `from` for an
address, `for` for what it is needed for), `declaration` (the text of the declaration, when it
is not the one an earlier arrival wrote down), and in `set`, for new bytes,
`origin` (the path they were read from) and `downloaded_from` (the addresses macOS
noted on the file). Since 0.3.2 a file in `set` can have `notes` of its own, from
`--list`; where both have one, its own counts and not that of the arrival. Addresses lose what may be a login: a name before the host,
what follows `#`, and parameters that are long or sound like one. An arrival
without these fields is from an older program and means the same. A reader passes
over fields it does not know. A source with `source.yaml` is written by one machine:
numbers and hashes of two cannot be joined. In the `.keep` of a project each computer
has its own numbers and its own chain of `previous`.

`looks` is there only after `--saw`: for each part (`of`; left out: the whole source)
how many names were `seen`.

## A command's output

`keep add FOLDER -- COMMAND ARGS...` stores what a command printed: its standard output as the name given, its
standard error as that name with `.stderr`, only when it is not empty (so `latest` of
`NAME.stderr` gives the last one there was, which may be older than `NAME`). Without `--name`, NAME
is made of the program or script, the files on the line that are there and the host of an address, and a hash of the
whole command and its folder (6 characters, more where another command has those): nothing else of the line, since names go into git with `SHA256SUMS`; `--name` is there to say more. `record.json`
then has `run`: `command` (the program and its arguments, as they were; no shell or
environment), `cwd` (the folder it ran in, from which a
relative path in `command` counts; missing in what 0.5.0 wrote, where nobody knows it), `exit` (-1 when a signal ended it), `signal`, `timed_out`, `stopped` (keep was told to stop
by that signal, and passed it on), `no_answer` (`exit` is 0, standard output has nothing but
blanks, and standard error has something), `start` and `end`. A run failed when `exit` is neither 0 nor in `ok`, or there is one of
`signal`, `timed_out`, `stopped`, `no_answer` and `not_said`. 0.5.0 did not write `no_answer`: a run whose first file is
empty and that has a second one, `.stderr`, is read as if it did. Its arrival is
`partial`, so it is no look and fills no period. All of it, the script too, is stored under `failed/`
before the folder and name (`failed/W-0040/page.txt`), once. Before 0.7.0 it was stored under the
name itself, and there readers pass over it where an earlier version is from no failed run, until
`explained` names the arrival. Under `failed/` the newest is current, also after one that was handed
over with the note `failed-command`; `explained` does not move it out. Its references
open like any other. A program older than 0.5.0 knows it only as `partial`, and gives the
failed output as the newest. Output of a run is never marked for being small, and may be empty.

From 0.5.2 to 0.5.7, and read as before: `ok` (the exit codes the caller takes for an answer, 0 always among them; left out: only 0),
`must_say` (texts that had to be in standard output, byte for byte), `not_said` (those that were not), and
`script`, the file with the commands as it was before it ran: `path` (its name in the source, NAME`.script/`FILE),
`origin`, `modified`, `at`, `sha256`, `bytes`. Its bytes are in `files/` and in `SHA256SUMS`, and never in
`set`, `handed` or `kept`: it did not come in, so it is in no list and replaces nothing, and opens by its name or reference.
Without `path` and `at` only its place and hash are known: it was above 1 MB or no text. What the script itself
loads is not looked at. A program before 0.5.2 passes over these fields: it takes a run with a code from `ok` as failed
and cannot open the script by name.

## What was at the source

What is handed over does not say what is there: most of it is kept already or not
due. `put --saw LIST` tells it, one name a line. The list has **everything that is at
the source now**, also what is not handed over this time; a list of only what is new
or due makes the rest look gone. A collector that cannot tell leaves `--saw` out.

- A name is that of the kept thing, as in a reference: for files the path as `latest`
  lists it, or a folder; for rows `ann#v1`. If a collector puts a date into the name
  it hands over, its list must have that name too, or everything stays `owed`.
- `--of PART` says that the list has only this part, and all of it: `ann` is the
  object or folder `ann`, `raw__*` every name that begins with `raw__`. Each part is
  compared with the last look at the same part, so give the same parts every time.
  When they are not all of the source, add `--partial`.
- `saw.txt` has only what differs from the list before, whichever arrival brought
  that: `+ name` is there now, `- name` no longer. No `saw.txt`: nothing differs. All
  of them in order, void ones too, give the last list:

```sh
cat <folder>/arrivals/*/saw.txt | awk '{n = substr($0, 3); there[n] = /^\+/}
  END {for (n in there) if (there[n]) print n}'
```

- `latest SOURCE --gone` works out three things: `gone`, `back` (it was gone), and
  `owed` (it is there and was never handed over), each since the first look that says so.
- A look counts for this unless its arrival is void or has a failed part, or it saw
  less than half of what the last one that counts saw in the same part. The last of
  these rings, until a look sees it again or `explained: {arrival: N}` says it is right.
- What this does not see: a slow loss that never halves a part between two looks; one
  small part that vanishes under a look at the whole (give `--of` for each); and a
  first look that is already broken, because there is none to compare it with.
- After an arrival with a `saw.txt` was lost and made void, `--gone` can be wrong
  about its names until the next `--saw`, which writes whatever differs.

## Pointing at something kept

A note, a table or another source that speaks of something kept gives its name and
the first 16 characters of its SHA-256:

```
keep:books/b/ch 1.txt sha256:b9206f47fe7c8d5d
keep:talks/ann#v1 sha256:4a67fd1506934744
```

The first is a file: the source, and the path as `keep latest books` lists it. The
second is a row: the source, the object (the row is in `files/ann.jsonl`), and the
`id` (several fields: joined with commas). The name goes up to ` sha256:`. It is
for people and says where to look, but it has to belong to the hash: a file or a row that
the source never had under that name is no good reference. When no source has that name
any more, others are looked through: for a file the hash alone decides, a row must have
that id in that object, and `keep` says where it was found. A row under the wrong
object is no good reference either, whether there is such an object or not; `latest` gives the right line. Only
while an arrival of the source is lost or cannot be read is it let through, because then nobody can tell. A later version of the item
changes nothing. The hash of a file
is that of its bytes. The hash of a row is that of its line as it is stored,
without the line break; every other character counts.

```sh
h() { if command -v shasum >/dev/null; then shasum -a 256; else sha256sum; fi; }  # Mac or Linux

# a file: prints the arrival that has it, the whole hash and the path in that arrival
grep -HE '^\\?b9206f47fe7c8d5d' <folder>/arrivals/*/SHA256SUMS

# a row: prints the whole hash and the row; 'v1', any text of the row, only makes it quick
cat <folder>/arrivals/*/files/ann.jsonl | grep -F 'v1' | while IFS= read -r row; do
  printf '%s  %s\n' "$(printf %s "$row" | h | cut -c1-64)" "$row"
done | grep '^4a67fd1506934744'
```

`<folder>` is the folder of the source, the one with `source.yaml` or `config.yaml` in it;
`~/.local/share/keep/*` in its place looks through all sources there. The file is
then `<folder>/arrivals/<arrival>/<path>` (its time there is the one the original had; when it was stored is `put` in the record; `latest --to` gives the files it writes that time too, or that of reading when that is earlier); hash it before you trust it. (A path with
a backslash or a line break in it is printed escaped, after a backslash.) No row?
Try again with `''` for `'v1'`, because an id can be written in another way, and with
`*.jsonl`, because the object can have a new name; every row is then tried, which
takes minutes. The example is a file with the one line `first edition` and a line
break, and the row `{"id":"v1","title":"Café \"one\"","n":1.0}`.

`keep put ... --refs` prints these lines (for a file whose bytes the source had
before: with the name they first came under, whatever it is called now), and `keep latest SOURCE NAME --refs` does it
later, with `ann#v1` as the NAME of a row; `keep latest '<the line>'` gives the bytes,
and `keep check --refs-in report.md` opens all of them in a text.

More than one line with the same whole hash is the same bytes stored more than
once, and any of them will do. Two different whole hashes, or no line after all of
this and no error message either, is a broken reference: say so, do not guess.
Neither the place and form of `SHA256SUMS` nor what is hashed can ever change. Put
the address and the title beside the reference: they are what is left when every
copy is gone.

## Rules a reader would otherwise have to know

- Two rows with the same `id` are one item. The one read last at the source is
  the current one. Arrivals without `--taken` follow each other as they were
  stored, whatever the clock said; one with `--taken` goes where its time puts it.
- An arrival stored later than now is marked: the clock was wrong.
- Rows are read by today's `id` and `time`; a row that lacks those fields is read
  by the ones it arrived under. A time without an offset is in the zone its
  arrival recorded; `-0800` and `-08:00` are read. A name such as `PST` is read only when that zone itself is
  called so at that moment (`PST` in winter in `America/Los_Angeles`); any other name could be several places, and is not.
- Two spellings of one id are one id: `"\u00e9"` and `"é"`, `7` and `7.0`.
- Void arrivals do not count, for reading or for holes.
- A part in `failed` rings until the next arrival without it: that one says that
  everything was read. In a backfill it is a mark instead, because later arrivals
  say nothing about old data. An arrival with a failed part fills no period.
- When an arrival is missing or cannot be read, nobody can say what is current,
  and `latest` refuses (in a project: one of this computer; see above). Put it back from a copy, or say with `void` that it is lost.
- A void arrival is still looked after; damage to it is a note, not a problem.
- A row that is not valid JSON or lacks an `id` or `time` field is kept, marked
  in `doubts`, and its bytes are its identity.
- A name whose line to cite it could not be read back (`" sha256:"` or a line break in a file
  name or row id) is refused, exit 2; `--name` calls a file something else.
- Two files with the same path are one file. The one read last is the current
  one. A file that is no longer at the source is still current.
- `covers` counts only when at least one file of the arrival was not already the
  proof of another period: the same statement handed over as another month does
  not fill that month. An arrival that was `partial`, had `failed` parts or held
  no file fills none. A period counts at most up to `taken`, because what came
  later cannot be in it: a month that was read on the 10th is there up to the 10th.

  **"I looked, and there was nothing new"** is no proof of a period, so without `quiet` `--nothing --covers DAY` does not
  fill one: a collector whose login has run out would turn every month green by itself. There are five ways to say it:

  0. Somebody looks every day and often there is nothing: declare how long that may go on, `quiet: 3d`. Then
     `keep put bank --nothing --covers 2026-12-27` stands for that day. `check` names those days each time, `newest` does not
     count them, and it rings (`only-nothing`) when for longer than `quiet` there was nothing else, from the first such day to
     the last. When something comes at last the long stretch stays a problem, until a line under `explained` says that it was
     true; the count then starts anew. `quiet: none` is refused here. To add `quiet` to a source that has data takes a line
     under `changed`, `{what: quiet, from: none, to: 3d, on: DAY, why: "..."}`: it holds from that day on. What was said before
     `quiet` was declared goes on counting for nothing; say it again.

  1. Days without anything are normal: do not name periods. The look counts, and `every` rings when nobody looks.
     `keep put bank --covers none new.pdf`, and on an empty day `keep put bank --nothing`
  2. The next file holds both days: `keep put bank --covers 2026-12-27..2026-12-28 both.pdf`
  3. The source answers "none today", with the date in it: keep that answer, the best proof there is.
     `keep put bank --covers 2026-12-27 answer-2026-12-27.json`
  4. Afterwards, by a person, with a reason, in `source.yaml` under `explained:`
     `- {from: 2026-12-27, to: 2026-12-27, why: "the bank was closed"}`

  When something often comes a few days late, `due: 7d` keeps `check` quiet for that long.
- For files, a whole day between two periods is a hole. The stretch after the last
  one may last as long as `due`, counted from the end of that period up to the last
  look: a monthly statement that comes two weeks after its month has `due: 45d`,
  however often somebody looks. Without `due` it may last as long as `every` and a
  day, and that is also what a `due` added later is compared with.
- The same name for two periods that do not touch (`activity.csv` every month) is
  marked: only the newest could be read back. Rename it and hand it over again.
- A file that comes back at less than half its size is kept and marked; readers
  get the version before it until `explained` names the arrival. That holds for
  as long as it stays that small, not for the next time. A folder that comes back
  with less than half its files, or empty, is marked too, inner folders from four
  files on; its other files are still there for readers. A backfill is not
  compared: older is often smaller.
- A hole is one of the whole source. A chat that goes missing while the others go
  on does not ring, because most chats are silent for weeks; the collector has to
  hand it over as `failed`. What must ring alone is a source of its own.
- `every` is about now: a long time without a look rings until the next look. What
  the source dropped meanwhile shows only as a hole.
- An arrival in which every file is empty is refused, but for that of a command, which
  has how the command ended: a broken collector looks
  like that. A look that found nothing is said with `--nothing`.
- A source that has ended gets `every: none` and, for rows, `quiet: none`, with
  their `changed` lines. Nothing is removed.
- With `every: none` nobody has to look, and without a `due` a stretch missing at
  the end is not reported. `check` says so each time.
- `check` reads a file of 64 MB or more at the first check after it came in, and
  again when the last reading is 30 days old. In between it passes when it is the
  very same file: size, times and inode are those of the last reading. Any program
  that writes to it, and any copy put in its place, changes one of them, so it is
  read at the next check. (On ExFAT and FAT a program that also sets the time back
  changes none.) A disk that goes bad by itself changes none either, and that can
  stay unseen for a month; `--full`, or `latest` on that file, finds it at once,
  and from then on every check does. The ok line says how many were not read.
- Of one source, a check reads about 64 GB of these at most: first those that are
  not the file that was read, then the longest unread. So a source of more than
  2 TB takes longer than a month to go round. 90 days unread is a problem.
- What is remembered about this is on this machine, not in the folder. Throwing it
  away costs reading everything again, 64 GB a check, and forgets which large files
  were found damaged until they are read again; `--full` reads all at once.
- `ls` reads a source again only when something in its folder is not the very same
  file as at its last check (size, times and inode, of every file), when another
  `keep` checked it, when the folder is in a git repository, or when `latest`,
  `put` or `check --refs-in` ran into damage, and always when an arrival has `not_compared_with`, because then another source has a say. Otherwise it gives what that check found, and `CHECKED` says
  when that was; only whether a look is overdue is worked out anew. So a disk that
  goes bad by itself shows at the next `check`.
- `.DS_Store` is ignored everywhere, and so are the `._` files macOS adds on
  ExFAT and FAT disks. Empty lines are not rows.

`keep latest` applies all of this. Read through it, not around it.

## What programs get

`ls --json` and `check --json` print one JSON object per source, each on a line of
its own, sources without a problem too. Both give the same names, and every name is
always there; `null` is "there is none" or "not known". Times are RFC 3339 with the
offset of the source's zone. Names may be added, so skip those you do not know; none
is ever renamed or given another meaning. All of them together are no JSON array: `jq` reads them one by one,
as in `keep check --json | jq -r 'select(.problems != []) | .source'`, and `jq -s` makes an array.
A script goes by the exit code or by `--json`, never by the words of a line, which begins with the source or the text.

`source`, `kind`, `who`, `folder`, `every`, `due`, `quiet` (as declared), `last_look` (when the newest look
at all of it read the source, `taken`, and not when that was stored, `put`: the same old file handed over daily is no new look),
`part_look` (the newest look, when only parts were handed over so far; `last_look`
is then `null`), `next_look` (by then somebody has to look), `oldest` and `newest`
(rows: an item; files: the first and the last second that a period covers), `items`
(rows or files as `latest` gives them), `arrivals`, `bytes`, `known_holes` (holes that
`source.yaml` explains), `problems`, `notes`, `hints` (what to write where), `checked`
(when all of this was found), `in_project` (it is the `.keep` of a project), `outside`
(where this computer has the large files, or `null`), `not_read` (how many files were not read),
`stays` (`here`, `only-here` or `null`). A `.keep`
that is not on the list has `folder`, `in_project` and a `not-listed` problem.

`text` of a problem, and each of `notes` and `hints`, is the line that `check` prints;
where that has no line of its own, how many large files were not read is a note, and so is what could not be read,
is only in the cloud or is not here whole yet.
A problem also has a `code`, and where it has a meaning `from` and `to` (its first and
last moment; without `to` it still goes on), `arrival` and `count`:

| code | what it says |
|---|---|
| `silent` | rows: no item for longer than `quiet` |
| `no-data` | files: no period covers these days |
| `only-nothing` | files: for longer than `quiet` there was only `put --nothing` |
| `not-looked` | nobody looked for longer than `every`; without `from`: never |
| `parts-not-read` | the last look could not read `count` parts |
| `marked` | an arrival is stored but looks wrong, or has files of a source with `stays` that could not be read then: explain it or make it void |
| `few-seen` | a look saw less than half of what the one before did, `count` names fewer |
| `lost` | an arrival, or files or rows that were kept, are no longer there |
| `changed` | files, the record or the list of files are not what was stored |
| `unreadable` | the arrivals, or files of one arrival, cannot be read |
| `foreign` | something was not put there by keep |
| `last-behind` | `.last` or `.last-NNNN` is gone or behind; the next put writes it again, but not `.last-1000`, for which `hints` has the line |
| `gone` | the folder or its declaration is gone |
| `not-attached` | the disk it is on is not attached |
| `not-listed` | it is not in the list of sources, so nobody checks it; also a `.keep` found below `look-in`, and arrivals in the `.keep` of a linked git work tree there, which `git worktree remove` would delete |
| `no-source` | no source is called that |
| `bad-declaration` | `source.yaml`, `config.yaml` or the list cannot be used as it is |
| `kind-changed` | `kind` was changed, which is never right |
| `unexplained-change` | the declaration was loosened, or `id` or `time` changed, without a `changed` line |
| `explained-too-wide` | an `explained` line covers more than one hole |
| `from-too-late` | `from` is later than the last look, so nothing is checked |
| `no-such-arrival` | the declaration has a line for an arrival that does not exist |
| `id-not-unique` | different rows share the `id` declared now |
| `plain-in-git` | git would hold the files in plain text |
| `git-unknown` | git could not say whether it would |
| `large-not-read` | `count` large files were not read for more than 90 days |
| `state-not-written` | which large files were read cannot be remembered |
| `not-read` | `count` files of a project have not been read for more than 31 days |
| `newer-format` | an arrival is stored by a newer `keep`; the source was not fully looked at |

A code keeps its meaning too. A new kind of problem gets a new one, so treat one you do
not know as a problem.

`check --citing REFERENCE --refs-in ... --json` prints one object per place: `file`, `line`, `text` and
`how`: empty for a citation of those very bytes, else `with another hash` (cut short, mistyped, or of something else), `without a hash`,
`under another name`, `cut short, may be it`, `only its hash`, `only its number` (an ID of 8 characters or more, or 12 hex digits in a file name),
`only its address` (that of its note `from`), `the folder or object it is in`, or `uses [LABEL]`: a line that points to a place in the same file which begins with that label (`[k1]`, `【k1】`, `[^k1]`, or several: `[k1, k3]`, `[k1-k3]`; what stands together below it counts with it, up to an empty line (unless what follows is indented under the label), a heading, or the next point or row of the same rank). A range counts when both its ends are labels of that file, and not in code; `[^1]` and `[1]` are two labels, `[^k1]` and `[k1]` are one unless the file says of both what they stand for. Where a label stands for two things, in two sections of a file, a line belongs to the one in its own section, and is shown for both when the headings and the rest of the file leave that open, or when one of the two may be a sentence that begins with the label (words behind it, and the citation further down); links `[1](https://...)`, wiki links `[[k1]]` and code (`row[1]` in backticks or a fence) are none. A code in other brackets, such as （A4）, is not looked for: write the citation on the line that uses it, or use `[A4]`. A line is named once, for the first of these that is in it. Places in records (`.jsonl`, and `.json` in a folder `archive`) are only counted, unless the file is named itself; `--json` gives them all.
A last object always comes, also when nothing was found: `places` (how many, without the last two kinds), `uses` and `whole` (how many of those two) and `files_read`, with no place a `note` that this
does not show that nothing cites it, and `not_read`, which lists the files and folders that were passed over, and the files that are not plain UTF-8 text all through:
what can be read of those is searched. The text is searched as it stands and with the escapes of JSON, HTML, links, quoted-printable mail,
Markdown, TeX and git undone, also when the name itself looks like one (`page=10.html`). Not found: a name that is cut short without dots or put together by a program (`{a,b}.html`, `keep:talks/ann#v1, #v2`),
source and name in two fields, a hash in groups or of fewer than 12 characters without the name, what is in base64 outside of mail, and a name in letters outside ASCII in quoted-printable mail that is not UTF-8. `.git` is not looked into, and that is not said. A hidden file that was not named is only named in `not_read` when it cites something.

`check --refs-in` does not look into a file that is no text (or is UTF-16), and names it: with
`--json` in `not_text` of a last object.

`check --refs-in --json` prints one object per text instead (`jq -r 'select(.bad > 0) | .file'` names those with a citation that does not hold): `file`, `references`, `bad`,
`older`, `examples` (lines that only show how to write one), `without_hash` (lines that
name something without a hash, which is not looked at), `error` (only when
the text could not be read) and `refs`, each with `line`, `source`, `sha256`, `ok`, `older`,
`failed_command` (how the command failed that printed these bytes), `void` (why the arrival it is cited from is
void, also when it holds because a project has it now), `doubtful` (true, only when so: it was read last, but is marked or was printed by a command that failed, so
`latest` gives the version before it, and `older` is false) and, when it does not hold, `problem`. `projects_not_whole` is there only when something is cited by a name from before its folder moved into a project, and that project cannot be read now, or not whole: something newer may be there. No name of a kept file is in it. When hidden folders, or hidden files with `keep:` in them, were passed over, a last object has
`hidden_not_read`, their paths. When only folders were named and nothing in them cites anything, the last object has `references`, 0, and a `note` that says so; the exit code is 1 then as for a citation that does not hold, so a script tells the two apart by this.

Whatever else takes `--json` and cannot answer prints one object with `error`, the text that
is also on standard error; the exit code says which kind it is.

`latest --json` has `same_bytes_failed` on a file that was handed over by itself when all
that is known of its bytes is a command that failed; its value says how it failed. The bytes
are no better for another name, until they were there before that command, a command that
went well printed them, or `explained` names the failed arrival.

`ls SOURCE --arrivals --json` prints one object per arrival, oldest first: `source`,
`arrival`, `put`, `taken`, `handed`, `kept`, `new_versions`, and only where there is
something to say `by`, `covers`, `failed` (how many parts), `partial`, `marked`,
`explained`, `void`, `nothing`, `taken_from` (`file` or `perhaps file`, as with `latest`),
`run` (how the command ended, without its command line and folder). No name of a file.

`put` and `add` with `--json` also have, where there is something to say, `taken_from` (`file`), `not_compared_with` (see `stays`), `may_have_moved` (exit 3: which project
cannot be read now, and what folder may have moved there, in words), and at the end
`to_commit` (the line that adds to git what is new in the project; it holds from any folder) and `no_task` (the task, when
the tracker of the project, `.work/items/`, has none like that). `declare --here --json` has `to_commit` too.
`check --refs-in --json` ends with `quotes`: how many lines
quote the original, which `keep` does not compare.

Exit codes, of every command:

- 0: fine. For `ls` also when there are problems: it lists, `check` judges.
- 1: `check`: every source was looked at, and there is a problem. `put`, `add`: refused,
  nothing was stored. `latest`: do not use what you got. `diff`: the two were
  compared and differ.
- 2: the call was not understood; nothing was done.
- 3: `put`: stored whole, but marked, or put into a project and not compared with a source that may have files that must stay
  out of it. `add`: the same, or the command failed.
- 4: it could not be done or looked up at all: no such source, object, row, folder or
  hash, no source declared yet, no `--saw` yet for `--gone`, only one version, seen once, or a
  damaged file for `diff`, or the list, a
  declaration, a folder, a disk or a text to check that cannot be read.
  `put` stored nothing, and what was handed over is not the reason; `add` also when the
  command could not be started. `check` gives it
  when one source or more could not be looked at; it still looked at the others and
  names every problem. A disk that is not attached is such a source: a 1 would say
  that somebody looked at what is on it.
