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
`.last`, which names the newest arrival and is replaced as a whole.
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
search for holes; without the line everything is as before.
*Test:* add the line, remove it, compare.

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
are not printed, with two exceptions: a refused `put` names the file that caused
it to whoever handed it over, and `latest`, `put` and `run` give the lines by which to cite what was asked for or just handed over.
*Test:* marked strings in content and in file names, searched for in all output.

**INV-16  The same problem is the same line.** `check` prints one line per
problem, and a line changes only when the problem does. Whoever runs it daily
can ring on new lines only, so an old hole does not cover a new one.
*Test:* `check` on two days in two time zones, compared.

## At the door

**INV-17  Logins are looked for where a source asks for it, and on every command line.** Without `logins` in its `source.yaml` a source stores what it is handed, private keys, cookies and tokens too, and says nothing: that is for a scanner of what is stored. The command line of `run` and every `--note` are always looked at, for `keep` writes them down itself. With `logins: sure` a login beyond doubt is refused, and what is only named like one is stored and said. The value is never named.
*Refused*, the whole arrival: a private key (PEM, also inside a string, and age); a browser's cookies; a header `Authorization`, `Cookie`, `Set-Cookie`,
`x-api-key` or `X-Auth-Token` with a value that no one writes by hand (16 characters or more, letters and digits, not words and numbers; for `Basic` a password with letters and digits), also behind `-H` and `-b` of `curl`; an address with a password as a line of `.git-credentials`, `curl -u NAME:PASSWORD`, `auth` of docker and npm, the secret key of AWS, the key data of a kubeconfig; and
behind the name of a login a token whose form is known: GitHub, GitLab, Slack, npm, Stripe (live), Hugging Face, SendGrid, AWS access keys, Google `ya29.` and `AIza`, a JSON web token, `sk-...` of OpenAI, Anthropic and
OpenRouter. A Google `AIza` key in a web page, which is a file that begins as HTML, is only warned of there: the page gives it to every visitor. Elsewhere it can be one of Gemini, which costs money. An example (`ghp_xxxx...`, one with `example`, `test-` or `your` in it, one that counts up), a password for `localhost` and a cookie that a server gives to every visitor (`__cf_bm`, `_ga`) are none. A browser's cookies in JSON are objects with a name, a site, a path, `httpOnly` and such a value.
*Stored, with a warning at `put` and `run`*, the names on record (`may_hold_login`), and one note per source at every `check`, exit code unchanged: a field that is only named like a login, by the rules below; a token of
those forms in the middle of a text, but for `AIza` and JSON web tokens, which pages give to every visitor; an address with a password in the middle of a line; and in a source of rows also a private key in a text, and what a message in JSON has in it. One old line does not keep a mailbox or a chat out. With `logins: strict` in
`source.yaml` these are refused too. In a git repository that would hold them in plain text nothing is stored at all (INV-18).
The list has token, cookie, password and the like. In the headers `Authorization` (after `Bearer`, `Basic`, `token`, `ApiKey`, `Bot`, `SSWS` or `OAuth`),
`Cookie` and `x-api-key` it is looked for behind the first word too, also as `curl -v` prints
them; so is a line of JSON inside another text, a YAML list, a line of `.git-credentials` and a
private key in PEM. A name that is longer than a listed one (`openai_api_key`, `X-Auth-Token`,
`spring.datasource.password`), a switch in a text (`--token=...`, `curl -u NAME:PASSWORD`) and JSON
inside a string of JSON, up to three deep, count too, but only with a value that looks made up: letters and
digits, no word, date, address or piece of a program. A value under eight characters, a `.netrc`, a field with another name (`file_token`, `next_page_token`, `ticket`), an object under a listed name, a header in the
middle of a line without `curl`, cookies in CSV, as `Set-Cookie3` or in a message in a chat, a `curl` command without quotes or in one line of a page, PuTTY and JWK keys, or anything in UTF-16 gets through without a word: the list lowers the risk and proves nothing. What a
program or a manual writes in place of one (`api_key=os.getenv("X")`,
`token: ${TOKEN}`, `password=your_password`, `xxxx-xxx-xxx`, `********`, `changeme`,
`[REDACTED]`) is not a login, and neither is a name made of words under `token`
(`next_page_cursor`); under any other listed field, words may be a password.
`put --not-a-login FIELD=WHY` lets that one name through, or that known form (`github token`), in the files of that hand-over only, and puts the reason in place of the warning;
the reason may not be empty or repeat the value, that of another field, or a cell of the table, what else is listed in the same files is still refused, a
browser cookie file or a jar of cookies is never let through, the record says which field
and why, and `check` shows it at every run without failing.
*Test:* a source without `logins`, which takes all of it without a word; each known form in a chat, in JSON, in an address and in a page, and what looks like it and is none; both answers of `run`, of its script, and of `--dry-run`; one per listed field, each longer name, switch and depth beside one much like it that is no login, one from standard input, and a chat message that merely talks about a
password, which must be stored. Let one field through with a second listed one behind it, in
each form that is read; try it on a cookie file; hand the same over again without the switch.

**INV-18  No private plain text in git.** A path inside a git work tree that is
neither encrypted nor ignored is refused, and `check` looks again every time,
because the rules can change after the file is stored. If git cannot answer,
that is a failure.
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
*Test:* a newer version, a damaged file, another source name, an empty report.

**INV-21  Where it came from is written down at once.** Each arrival says who
handed it over, with which program, on which machine, and under which declaration;
new files say where they lay. No login is written down with it: a note or a command line of `run` with a token of a known form in it (INV-17) is refused.
*Test:* an address with a login in every place that can hold one.

**INV-22  What is new since last time can be asked for.** `latest --since N` leaves
out nothing that came in after arrival N, and says which number to give next.
*Test:* a new file, a new version, a new row, and nothing new.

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

**INV-29  A pointer is never taken for something kept.** Every answer that rests on one
says so, it fills no period and is no look, and bytes other than those it names are never
given out. Until its day, a file that is gone or changed rings, unless the disk it is on
is not attached. The same bytes, once handed over, take its place.
*Test:* files that are there, changed, changed with the same size and time, gone, past
their day, explained, void, and handed over later under another name.

## A command

**INV-30  A command is kept as it spoke, and a failed one is never taken for an
answer.** `run` stores standard output byte for byte, and standard error beside it,
with the command line and how it ended. One that exits with a code that is no answer, is ended by a signal,
runs past its time, prints nothing but something on standard error, or lacks a text it had to say, is stored and said, exit 3: it is no look, fills no period, does
not replace a good version in `latest`, and does not turn `check` red by itself. A
command line with a login is refused before it runs, in the shapes that common tools take
(`-u NAME:PASSWORD`, `PGPASSWORD=`, `mysql -p...`), which are not all there are, and so is what `put` would refuse
whatever the output is; output with one is not stored,
and it is said that the command ran (what is only named like a login is stored with a warning, as by `put`). The script that was run is kept as it was before, apart from what came in,
and goes through the door before anything runs; only for it does `run` take `--not-a-login`.
When its output is refused or cannot be stored, it stays in a folder for
this user only, among the temporary files and in no source, current folder or repository, and the answer says
where it is and how to delete it: a command may not be one to run twice. The command to hand it over says when it ran,
and gives what is no answer a name of its own, under `failed/`; the notes `failed-command` and `command` say then what `run` would have written down. The command line is not printed, since not every login in it is recognised. If it cannot stay, the answer says that too.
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

**INV-33  What is worked out is said, and what is not sure is asked for.** A folder comes from `places.yaml` and one number of a task, never from
what was stored before; what was added to `--under` is said. When there is no such folder yet, but one for a task of that number elsewhere, nothing is stored and the
folders are named. A name is made only for what has none: standard input and the output of a command.
*Test:* two repositories with the same number, a link, two numbers, none, a folder without a line, a broken list; long addresses that differ at their end; the same command twice, and one switch more.

## Comparing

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
