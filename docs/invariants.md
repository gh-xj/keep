# Invariants

What must stay true, each with the way to find out. The tests are in
`internal/cli/`, named after the number they check; they run commands and look
at the disk, because searching the source code proves little.

## On disk

**INV-1  Same bytes.** A stored file has the hash of the file handed over; a
stored row is byte for byte the line handed over, including key order, number
form and characters that are not valid UTF-8.
*Test:* odd files and odd JSON lines, compared by hash.

**INV-2  Created once.** An arrival only creates new files, and they are
read-only from then on. This holds for rows that keep growing and for `keep`'s
own records too: there is no append to an existing file. The one exception is
`.last` (in a project `.last-NNNN`), which names the newest arrival and is replaced as a whole;
`declare --here` also writes the `.gitignore` of `.keep` again when it does not keep the originals out of git any more, and names the lines that are gone with it.
*Test:* hash, size and modification time of everything old are equal before and
after every command, including failed ones.

**INV-3  A path survives.** Files from subfolders keep their relative path, and
two files with one name do not collide.
*Test:* a folder with `a/x` and `b/x`.

**INV-4  Whole or nothing.** Killed at any moment, an arrival is either complete
or not there, and what is left over does not block the next one. Two writers at
once both end up whole. In the folder for large files two things hold the next one up: an empty `source`, for a minute, which a killed put leaves only on a disk without hard links or when it was of a `keep` before 0.13.0 (INV-39); and what a killed put
left there, on a disk that has no room for the same files twice, until somebody deletes it or takes it away: it is moved aside, never deleted, and the next put copies its files anew.
*Test:* `kill -9` at random points, a full disk, two writers; a put killed with its large file in place on a disk image that has room for one copy.

**INV-5  Accidents show.** Each arrival has a record of its files and hashes. A
missing, shortened, edited or extra file makes `check` fail, also when a whole
arrival is gone, the newest one included, and also when somebody stored a file there without `keep`.
This guards against accidents, not intent: the records are on the same disk, and
whoever changes both is not caught.
The one delay: a file of 64 MB or more that went bad on the disk, with size, times
and inode as they were, shows when its last reading is 30 days old, or with
`--full`; once found, it stays a problem until it is good again. A file that a
program wrote to, or that was put back from a copy, is read at the next check, as
far as 64 GB a check go. What `check` remembers for this only ever spares a file
that was read and found whole: lost or wrong, it leads to more reading, and when it
cannot be written, that is a problem of its own.
*Test:* do each of these to a copy, to the newest arrival as well as to an old one;
a large file edited in place, checked for months, daily and now and then.

**INV-6  Readable without `keep`.** *Test:* a script using only `ls`, `cat` and
`shasum` lists what a source holds and proves it whole.

## What it recognises

**INV-7  Again is free.** The same arrival twice stores no second copy, but
does record that somebody looked.
*Test:* run twice; also in another time zone, and in another order.

**INV-8  A change is a second version.** The same item with different content
keeps both, and the count of new versions is printed.
*Test:* an edited row; a nickname changed on every row of one person.

**INV-9  One way out.** `latest` gives every item once, a row or a file, in its
current version, without void arrivals: twelve statements handed over one by one
are twelve files, and a folder in which one file of seven changed is seven. The
rule for merging versions exists here and nowhere else, so every reader goes
through it. When an arrival is missing or damaged, it refuses.
*Test:* four statements in four arrivals (the first version gave back one, a
first-time user noticed); one changed file of seven (the prototype gave one); an
item edited twice and one edited back; an old export handed over after a newer
one; the same question before and after a void line.

**INV-10  Void is reversible.** A void arrival is skipped by readers and by the
search for holes; without the line everything is as before. The line goes by the number as it is written, and by no other: `000012` is arrival 12.
*Test:* add the line, remove it, compare; each way to write a number, here and under `explained`, and what is none.

## What it reports

**INV-11  Three silences, three messages.** `check` fails, and says which source,
which days and which of these it is: nobody looked for longer than declared; the
last look failed for some part, and how many parts; or the items themselves are
silent for longer than declared, or for files, no period covers those days (after the
last period: not within `due`). The last is measured between neighbouring items over everything kept, the final
stretch ending at the last look, so a hole is found even when every run
succeeded and `check` itself missed a week.
*Test:* stop the collector; make one chat fail and the others pass; hand over
the same old data every day. On two years of real
chats: eight silences rang and no ordinary day did.

**INV-12  Late history fills its own hole and nothing else.** Rows with old
timestamps close the silence they fall in and do not make a source look alive
today.
*Test:* backfill one of the holes; backfill a month that ended long ago.

**INV-13  Green cannot be bought.** An explanation covers one hole with a start
and an end. A declaration looser than the one recorded with an earlier arrival
fails `check` until it carries a date and a reason, and is printed after that.
What was a hole before that date stays one.
*Test:* double the allowed silence; move `from` past the holes (what a first-time
user did when told not to report one); explain one hole and open a second.

**INV-14  One bad source never hides another.** `check` goes through all of
them, names each problem, then exits 1, or 4 when one could not be looked at. A declared source whose folder is gone
is a problem, not an absence, and so is one on a disk that is not attached.

**INV-15  Nothing private is printed.** Output holds source names, dates, counts
and arrival numbers. File and object names often carry a person's name, so they
are not printed, with three exceptions: `check` names a file of a project that is of a source with `stays` (INV-36), because somebody has to find it; a refused `put` names the file that caused
it to whoever handed it over, and `latest`, `put` and `add` give the lines by which to cite what was asked for or just handed over.
*Test:* marked strings in content and in file names, searched for in all output.

**INV-16  The same problem is the same line.** `check` prints one line per
problem, and a line changes only when the problem does. Whoever runs it daily
can ring on new lines only, so an old hole does not cover a new one.
*Test:* `check` on two days in two time zones, compared.

## At the door

**INV-17  `keep` writes no login down itself.** The command line that `add` runs, what `--must-say` looks for and every `--note` are looked at before anything runs or is stored, for these go into the record:
a private key, a token whose form is known (GitHub, GitLab, Slack, npm, Stripe, Hugging Face, SendGrid, AWS, Google, a JSON web token, `sk-...`), and a value behind the name of a login, as a header, a switch,
a setting or in the shapes that common tools take. It is refused by the name of the field, and the value is never printed. The list lowers the risk and proves nothing.
What a program or a manual writes in place of one (`${TOKEN}`, `your_password`, `xxxx-xxx-xxx`, `[REDACTED]`) is none.
What it is handed, and what a command prints, is stored as it is and not searched: that is for a scanner of what is stored.
*Test:* each form on a command line and in a note, beside what looks like it and is none.

**INV-18  No private plain text in git.** A path inside a git work tree that is
neither encrypted nor ignored is refused, and `check` looks again every time,
because the rules can change after the file is stored. If git cannot answer,
that is a failure. The `SHA256SUMS` of a project's `.keep` are meant to be in git, names and hashes
and all, and `check` has a note when they are not after a day.
*Test:* a new folder outside the encryption rules; rules removed afterwards; a
broken `git`.

**INV-19  Offline and nameless.** No network package is linked in, and no source
is named in the code.
*Test:* the import list; a search for the declared source names.

## Citing

**INV-20  A reference stays good, or says that it is not.** It stands for the bytes
it was made for, whatever came in under that name since. Bytes that are gone or
changed are never given; a text without any reference is not called fine. Name and hash
belong together, for a row its id and its object too, and the answer for a line does not depend on what
else is checked with it. What looks like a reference and cannot be read is a bad one; a
name without a hash is pointed out. Bytes are
cited by the name they were just given, also when they were kept under another one before; every name stays good.
What is only in a void arrival does not hold, and the answer names the arrival and the reason.
What is cited and doubtful is called that, and not older than what `latest` gives.
*Test:* a newer version, a doubtful one, a damaged file, another source name, an empty report; a file, a row and a file of a project,
each void, with another row of that object seen again since.

**INV-21  Where it came from is written down at once.** Each arrival says who
handed it over, with which program, on which machine, and under which declaration;
new files say where they lay. No login is written down with it: a note or a command line that `add` runs with a token of a known form in it (INV-17) is refused.
*Test:* an address with a login in every place that can hold one.

**INV-22  What is new since last time can be asked for.** `latest --since N` leaves
out nothing that came in after arrival N, also what went back to an older version, in the list as in the content, and says which number to give next.
What became void since, or was accepted by `explained`, counts as a change too, and the arrivals that became void are named: what was void or accepted then stands in the declaration
that was written down with the arrivals up to N. In the `.keep` of
a project, where several computers count, it is refused.
*Test:* a new file, a new version, a new row, a file and a row that went back, one that became void, a marked one that was accepted, and nothing new.

**INV-28  What is kept can be cited at any time.** Not only when it is put: for a
file, a folder or a row, `latest --refs` gives the line that `put --refs` gives for
the same bytes, for the version that is current. What is not there is an error that
says what is missing, never an empty answer. What comes from standard input is cited
like any file.
*Test:* names and ids with `#`, a slash at the end, two spellings of one id; a newer
version and a void one; an unknown object, an unknown id, no hash.

## What was at the source

**INV-23  The lists add up.** The names given with `--saw` can be put together again
from the arrivals with nothing but a shell, also when some of these are void. A
list that was lost is made up for by the next one.
*Test:* random looks and voids, added up with `awk`; an arrival taken away.

**INV-24  Gone is only what a look did not see.** A name is gone when a look that
counts was at its part and did not have it: not because it was not handed over, nor
because another part was looked at, a part failed, or far too little was seen.
What is gone is still given back.
*Test:* random looks at parts, failed, broken and void ones, against a second
way to work it out.

**INV-25  Far too little rings.** A look that saw less than half of what the last one
that counts saw in the same part is one line in `check`, the same line until a look
sees it again or `explained` names the arrival.
*Test:* 0, 1 and 0 of 3 on three days; explained; and a file that is there and not due.

## A command

**INV-30  A command is kept as it spoke, and a failed one is never taken for an
answer.** `add -- COMMAND` stores standard output byte for byte, and standard error beside it,
with the command line and how it ended. One that exits with a code that is no answer, is ended by a signal,
runs past its time, prints nothing but something on standard error, or lacks a text it had to say, is stored and said, exit 3: it is no look, fills no period, does
not replace a good version in `latest`, and does not turn `check` red by itself. A
command line with a login is refused before it runs, in the shapes that common tools take
(`-u NAME:PASSWORD`, `PGPASSWORD=`, `mysql -p...`), which are not all there are (INV-17), and so is what `put` would refuse
whatever the output is. The script that was run is kept as it was before, apart from what came in.
When its output cannot be stored, it stays in a folder for
this user only, among the temporary files and in no source, current folder or repository, and the answer says
where it is and how to delete it: a command may not be one to run twice. The command to hand it over says when it ran,
and gives what is no answer a name of its own, under `failed/`; the notes `failed-command` and `command` say then what `add` would have written down. The command line is not printed, since not every login in it is recognised. If it cannot stay, the answer says that too.
*Test:* a failure after a success, only failures, a smaller and an empty output, a
timeout with a child, only standard error with exit 0, a program that is not there, each form of a login.

**INV-32  "Nothing" does not stay green.** `put --nothing --covers P` stands for P only in a source of files that declares
`quiet`, and only as long as there was nothing else for no more than that. Then `check` rings until somebody looks and says why, with a line under
`explained:` that begins where the silence begins and ends no later than the day of the last look; then the count starts anew. A line for a day
in the middle explains that day only. The count runs from the beginning of the first "nothing", by the clock and not by days; what lies between the last file and that is a hole as anywhere. A `due` that is longer than `quiet` allows
only days about which nobody said anything, and not more "nothing". A
source without `quiet`, and what was said before it was declared, are as they were.
*Test:* a collector that says "nothing" every day; the same with a long period, with parts that failed, with the same file, and in a source that never
had a period; `quiet` added later, dated too late, or explained; the line that `check` proposes, taken as it is; another hole explained, or a day in the middle.

**INV-33  Whose task it is has to be said, and what is worked out is said.** A task number without a
project is never stored: not in the current project, not one that only it has. Nothing is written, no
command runs, and the answer has a line to copy for each project, this one marked. The nearest `.keep`
gives the source only when no number is said. `closed` refuses everything. `put` never makes a
`.keep`, and no original lies in a linked git work tree: its main checkout has the `.keep`, or nothing
is stored. A project before a colon beside another source is refused; a folder of the named project whose name only looks like one is a folder. After `was`, old commands and old citations go on working, and
say when the project has another version, or cannot be read. They lead to where the file is in the project, also when its folder kept its name there. One file that was moved by itself never
speaks for its neighbours: where the records leave several places, nothing is stored and each is named. A name is made only for what has
none: standard input and the output of a command. The same command in the same folder keeps the name it has there, and only
the program, the script, files that are there and the host of an address go into it, since names go into git. A name that is no source and is most likely a file,
or a command, is answered with the line to write, not with how to declare it. A citation where a source or a folder is wanted
opens when it has its hash and `latest` is asked, and is answered with the command everywhere else. The name of a kept file is no new folder.
*Test:* from inside a project, another, a closed one and none: a whole task, a number alone (also
under `failed/`), no `--under`; a source named; a folder that moved, on a computer with and without the
old source; random moves against a model that knows where each file went; linked work trees, a submodule, a bare repository; long addresses that differ at their end;
the same command twice, one switch more, and one stored under the name of an older keep; two whose short hash is the same; a word searched for, a long number and a plain argument, which are in no name and no `SHA256SUMS`; old files with `--taken file`.

**INV-34  Two computers may store at once, and what one is missing blocks nothing.** In the `.keep` of
a project no two computers write one file but `config.yaml`, `.gitignore` and `README.md`. After a
sync both see everything of both. What another computer stored and is not here whole is passed over
for 24 hours, and rings after that, but when nothing at all is here whole `check` exits 4; it never stops `latest` or `diff`, which say that something newer
may be there. What this one stored, or what was moved in, is lost at once; when nothing vouches for the newest that was moved in, `check` says so. What had been seen comes before what was stored
later, whatever the clocks said. Two computers that drew one number, or a copy of one computer's
settings, go apart, and nothing that was stored changes. A second copy of a file is reported.
*Test:* the originals deleted as `git clean -x` does it, with and without `.last-NNNN` and the number of the
computer; two computers with a list and a copy each, synced both ways; each part of an arrival held back,
on the first day and after it; bytes shared with an arrival on its way; one number drawn twice, before
and after a sync; a number lost; a copied settings folder; a clock a year ahead, also a void one;
arrivals with short numbers beside long ones; a conflicted copy of the rules; `.last-1000` gone, garbage or behind.

**INV-35  Every `.keep` is found, or reported.** Below `look-in`, a `.keep` that is not on the list, one
that was moved, and a folder that nobody can look into are each a problem of `check` and of `ls`. A
listed source that is not there is one too. The `.keep` that one stands in works without the list, which `check` notes, and
only storing puts it there. Two of one name are refused. A `.keep` without its rules is reported, and
from inside it nothing goes anywhere else.
*Test:* a copy on a second computer, with an empty list: `check`, `latest`, `--dry-run` and a refusal,
then `put`; another of the same name; rules that cannot be read, rules that are gone; a moved project;
a folder without permission.

**INV-36  What stays on a computer goes into no project.** A file of a source with `stays: here` or
`only-here`, and the same bytes under any name, are refused by every `.keep`, and nothing of that
hand-over is stored. A source whose declaration cannot be read may be one of those: what is kept in it is refused, by
the hashes that can still be read, and nothing else is. Where hashes are missing too (its folder is gone, its disk is off, an arrival
is damaged, nothing says of what kind it is), what comes in is stored, exit 3, and the answer names the source it was not compared with. `keep` is used on private machines, and
whoever shares data answers for it at the moment of sharing, so a doubt is a warning and never a reason not to store.
The doubt is not lost: the record has it, and `check` names those arrivals in one note for each source until that source, and not a new one of that name, can be read and has none of
their files, by its hashes, or somebody has spoken of the arrival. If it has one, that is a problem, and after `void` or `explained` still a note. Rows are not compared then, and `check` says so.
A project cannot have `stays`, so one that is away is not asked.
Whole files are compared, the script of a command too, and for a rows source whole lines: not text that
was changed, and not files under 64 bytes. What moved into a project is not stored in its old folder
again.
*Test:* the same bytes under another name, the path in the source's own folder in either case, another
file, what a command printed, its script, rows of two arrivals in one file; a declaration that is broken or gone, a record that
is damaged, arrivals and a folder that are gone, each with a file of that source and with another; the source back again, with and
without the same bytes, with rows, without `stays`, off the list, and on another computer; the arrival void and explained; each
way of writing the old folder.

**INV-37  Not read is neither good nor lost.** A large file on a disk that is not attached or is another
computer's, and one that is only in the cloud, are counted, not taken for read and not taken for gone.
`check` says how many and why, with `--json` too and beside a problem, and which files it could compare with nothing, and exits 0; nothing is fetched for it without `--full`. In a project it
rings after 31 days, but never for a disk of another computer. What needs such a file exits 4. A large
file is never put on a disk that is not there, its place is what the rules say, not what a link says,
and a record names no disk. Nor is it put into the empty folder that a disk leaves where it was attached: a folder
that has neither the file `source` nor one of the large files which the arrivals of the project speak of is refused. A folder for large files that was deleted from a disk that is there is a
loss.
*Test:* the disk taken away, renamed, damaged, and its folder deleted; a broken link; `large: none`; a file made to look as
if it were in the cloud, with and without `--full`, and one that cannot be fetched; an empty folder in the place of the one with the large files.

**INV-39  A folder for large files serves one project.** A put never replaces, moves aside or mixes in with the
large files of another project, also one of the same name, on another computer or declared anew on this one; it is refused, and the dry
run says so too. Into a folder that has large files it is let only where its arrivals say that one of them is its own, or cannot say, being void, not here whole or not readable: an arrival of its own
without a large file does not make what stands under its number its own. Only what a put of this very project that was killed left under that number is moved aside, never deleted, and the put says where to as soon as it has moved it, before it copies a file, and again when it is refused after that: until the arrival is in place, a file in `.incoming/`, one
for each project, lists the files that this put had built, each with its hash, and what stands under the number has to hold exactly those, byte for byte; they are read once for that.
No number that a disk gives out is proof of anything here, so this holds on FAT32 and exFAT as on the disk of the computer: there a new folder gets the inode of one that was taken away.
A put that is about to put large files under a number first removes such a list of another put when its files are nowhere any more: the same bytes can be those of another project.
What cannot be proven stays where it is, also when the project was moved since, and the put is refused.
A project that got another name is refused too until `<at>/source` has the new one, and is told to write it there: its own arrivals say what it was called before. Where the list of this computer has another project of that name, it is a copy of that one, and is told to take a folder of its own.
The file `source` is there whole or not at all where the disk has hard links. An empty one is what a put left that was killed between making the file and writing the name into it: one of a `keep` before 0.13.0, or one on a disk
without hard links, as FAT32 and exFAT. For a minute another put may be writing it just then, and a put is refused; after that the folder counts as one without the file, and what is in it says who may store there. The empty file is
moved aside and looked at before it is deleted: one that has a name after all is put back, over nothing, and the put is refused. Two puts that take an empty one in the very same moment are not caught on a disk without hard links.
Not caught: two projects of one name that store the first large file at the same moment. Where their numbers differ, both stay whole; where not, as with settings that were copied, one is refused, also when it is run again.
Nor a second project of that name which stores its first large file while the folder has none of the first, as after those were taken away by hand: then only the name says whose the folder is.
Nor two of one name and one computer number whose large files are in one folder all the same, as a `keep` before 0.13.0 let them come to be, which took any arrival of the second under a number
that was there for a sign that the files were its own: they stand side by side under other numbers, exit 0, and both stay whole; the first that comes to a number of the other is told to give that one a folder of its own.
`check` of each notes the files of the other as files that no arrival of it speaks of, as it notes what a killed put left: by name and place, and without a word on what to do with them. What stands under a number of
another computer it does not note: the project may have stored that there, and nothing here says so before git has brought the list.
Nor such a second project that still runs a `keep` before 0.13.0, which leaves the list of a killed put where it is: when it stores the very same bytes under that number after what was left was taken away
by hand, the killed put, run again, takes them for its own and moves them aside. Nothing is deleted, `check` of the other says that they are missing unless that put stored the same bytes there again, and the put names the case in which what it moved is not to be deleted.
Nor such a second project on this release when the folder that the killed put had built in `.incoming/` was deleted by hand and its list stayed: a list without its folder says that the files under the number are those
of that put, and the second project may have stored the very same bytes there since. They are moved aside in the same way.
*Test:* another name; the same name on two computers and after the first left the list; the `.keep` of another
project, its own, the folder of a source; one of the same name and number that is just storing; a race that was lost, and the same put again; a put killed after the large files were in place, also when
the next one was refused, the state folder is gone, or the project was moved; what stands under the number with another file, other bytes, a link, or what macOS writes beside files; what the
killed put left taken away and the other project storing, on the disk of the computer and on disk images in FAT32 and exFAT, also attached again (made with `hdiutil`; skipped where there
is none); the same bytes stored by the other project; a list whose files are still where they were built; a put that is refused after it moved what was left, and one that is killed after it; a project declared anew, and one with copied settings, after each has arrivals of its own under the numbers that are there;
two of one name and number whose large files a hand put into one folder; what a killed put left under a number that a small arrival took, with its list and without; the same bytes put there as an older `keep` does, and a list that was left without its folder;
an empty `source`, new and old, in an empty folder and in one with large files, for their project and for another, one that got a name in the meantime, and that a kill leaves none where the disk has hard links; a project under a new name, and a copy under one; what `check` notes of all this, and that it notes nothing of what the same project stored from another computer.

## Comparing

**INV-38  A date that nobody looked at is never shown as one that somebody knew.** With `--taken file` the record says so,
and so do `latest`, `ls --arrivals` and the answer to `put`; each file goes by its own time, also where versions are put in
order. What `latest --to` writes has the time of the original, so handed over again by it, it does not become the newest. Where one time stands for all (rows, `--covers`), files of different days are refused. Of an older record it is said
that it may be so.
*Test:* two files of different months, a day that was said, an old record; versions handed over in both orders; rows of two days.

**INV-31  Different means compared.** `diff` exits 1 only when it has both sides and they
differ, 0 when they are the same, and 4 when one could not be looked up, also when a kept
file is damaged or a name has only one version that was read once; read again and unchanged is "the same", exit 0. It takes versions by the rules of `latest`,
so void arrivals do not count, writes nothing to a source, and above its limits says that
the two differ without showing how.
*Test:* two references and a name, for files and rows; a void version, one edited back, a
damaged file, binary and large content; random lines, put together again from the diff.

## For programs

**INV-26  A program can rely on it.** `ls --json` and `check --json` give one object
per source with the names in `docs/format.md`, in both the same. A name, a problem
code and an exit code may be added; none is ever renamed or given another meaning.
Every problem has a code, and its text is the line printed without `--json`.
*Test:* the names, written out; a search of the source for a problem without a
listed code, and of `docs/format.md` for a code that is not explained.

**INV-27  `ls` says what a check would say.** It answers from the last check of a
source, and says when that was, only while every file there is the very same one.
Lost, damaged or old, that memory costs time and never truth. What it cannot see is a
disk that goes bad by itself: that shows at the next check, or as soon as a reader
runs into it.
*Test:* some 25 things that can happen to a source or to the memory, and after each
one `ls` and `check` compared.
