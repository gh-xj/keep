# Changelog

## 0.13.0 — 2026-12-29

`keep` is being followed by [evid](https://github.com/gh-xj/evid), which is not ready yet. Nothing changes for a store of today.

Look at this once after the upgrade:

- `000012` under `void:` and `explained:`, and in `latest --since`, is arrival 12 now. Before, it was read as octal and voided arrival 10, and `check` is fine with either. Where a rule
  has zeros in front, look at `keep ls NAME --arrivals`. `12.0`, `1_2` and `0x0c` are refused.

Refused now, exit 2, with nothing stored:

- A flag that takes one value and is given twice. Before, the last one counted: `--covers 2026-01 --covers 2026-02` recorded February alone.
- `put` and `add` by the old name of something that moved into a project, when it is not certain where it went. The answer has a line to copy for each place, with the name that the
  file has there now. Before, it could go to the wrong project, or the answer named only the folder, and who did that had the file twice.

Large files of a project (`large:`):

- Two projects of one name could store into one folder, and one took the files of the other for what a killed `put` had left. Now a project is let into a folder with large files only
  when one of them is its own.
- What a killed `put` had put in place there is moved to `left-NUMBER-TIME/` when the next large file comes, if it is proven to be that. `check` notes it until you take it away.
- The empty folder that stays where a disk was attached is refused once the project has large files. Before, the next one was stored there, and hidden when the disk was back.
- A killed `put` could leave the file `source` empty, and every later one was refused. Now it is there whole or not at all (FAT32 and exFAT cannot do that), and an empty one is
  written anew after a minute.

`declare`:

- It removes nothing without a word. Before, `declare --here` made the link to a large file `film.mov` again and deleted an original that was called `film.mov.new`; `check` says "files
  missing" then. It also dropped your lines in `.keep/.gitignore`, and `declare` the comments in `sources.yaml`. That `.gitignore` is now written anew only when it lets originals
  into git, or git cannot be asked, and the answer names the lines that are gone.
- `declare --here` says, exit 1, when `config.yaml` is empty, has a mistake in it or another name than the list, or when a file could not be written, and what to do. Before, it could
  say that the project is on the list, exit 0.
- A source that had dropped off the list is put back with exit 0, unless what you give differs from its rules. Before, always exit 1.

Lines that `keep` prints for you to run:

- Some lost something: newer rules under an older text, a file of the same name, the only record of an arrival. These are mended.
- When what a command printed was stored under a task that the tracker does not have, `add` gives the line that stores the same bytes under the right one.
- For a copy of a listed project, `check` says what it needs to be one of its own: a name, and a folder for large files.
- The reason in `void:`, `explained:` and `changed:` stands in quotes. Write `\"` for a `"` in it, and `\\` for a `\`.

`SECURITY.md` says how to take a login out of a large file.

## 0.12.0 — 2026-12-28

- What was stored in a project without being compared with a source that may have to keep it (exit 3) is on record: `not_compared_with` in `record.json`.
  `check` names those arrivals, one note for each source. When that source can be read again, it compares by the hashes: no match, and the note is gone, unless that source has nothing from before, as one that was declared again;
  a match is a problem, exit 1, with the file, the source and what to do. Before, only the answer to that one `put` said it. Arrivals stored by 0.11.0 do not have it.
- `check --refs-in` said "a newer version of what is cited came in since" of a citation of the newest version, when that one is marked and `latest`
  gives the version before it. It says now that what is cited is doubtful; with `--json` `doubtful` is true and `older` false.
- After a move the old name leads to the path that the file has in the project, also when its top folder kept its name there
  (`was: [work/house, work/lab]`, and `lab/W-1/a.txt` in the project), and when only the records say what moved (`was` of a member). Before, `latest`
  by the old name gave an old version without a word, and `put` by it stored beside the folder that was meant.
  Files that only the project has are counted once when two folders moved into it.
- When files of one old folder went to several places, or two projects have the same `was`, the records of that very folder say where `put` and `add` by the
  old name go. When they do not, nothing is stored (exit 2), and there is a line to copy for each place; `latest` says "may be". Before, two projects
  with the same `was` gave it to the first by alphabet.
- `put` by the old name of a folder is refused when that very file has another name in the project now, with the command for a new version of it.
- `put house --under trips/W-7` asks when `trips` is a project that is not on the list. Before, it was stored into `house`.
- When a project cannot be read, `latest`, `diff` and `check --refs-in` by any old name with a folder say so, not only when that folder has the name of the project.
  When only its `config.yaml` is lost or has a mistake in it, they still know what moved there.
- `put` and `add` into a folder of a source, while a project that it may have moved into cannot be read, store it there, exit 3, and say so, with `--json` in `may_have_moved`.
  Before, a folder like a task was refused, and any other was stored without a word.
- `put house --under lab/W-1` and `add lab/W-1 --source house` store into the folder `lab/W-1` of the project `house` when no project is called `lab`; so does `lab:W-1` when
  `house` has a folder `lab`. Before, they were refused. What is still refused comes with the way to write that folder.
- `latest --since` gives what is current again because a later arrival became void, and what is current since a marked arrival was accepted, and names the
  arrivals that became void. Before, it said nothing of either.
- `latest PROJECT W-0204/` notes that there is a folder `w0204/` too. When neither is there but a folder above it is in another spelling, that one is named.
- `put` and `add` into a project that is not on the list say where it is and how to put it there, as `latest` does.
- When the `config.yaml` of a project is lost, `check` and `declare --here` give the command that brings it back from the project's own
  records also when arrivals moved in from another source are newer than these. Before, they said that the records had only the text of the other source.
- Where git and a record both have the text of a lost declaration, the newer comes first, and the other is named as what to use only
  if that does not work. Before, git always came first, and following both lines in order could end with the older text.
- The skill is for the beginning of research and for the end of a report too, also when nothing is cited yet, and says so in its description.

## 0.11.0 — 2026-12-28

- One source that cannot be read no longer stops every `put` and `add` into every project. What is kept in it is still refused, by the
  hashes in its arrivals, also when its declaration is broken or gone. Where these cannot be read (folder gone, disk off),
  the files are stored, exit 3, with one line that names the sources they were not compared with; `--json` has it in `not_compared_with`. Before, nothing was
  stored, no command ran, and what came from standard input was lost.
- A file of a source with `stays:` went into a project without a word when the record of its arrival was damaged. It is refused by
  `SHA256SUMS` now; when that is gone too, the answer says that it was not compared.
- A refused `put` or `add` no longer puts a project on the list of sources.
- When a declaration is lost, `check` and `declare` give the whole command that brings it back: from git, when it was committed, and
  from the records; with the time that text is from, and that lines written into it later (`void`, `explained`, `stays`, ...) have to be added again.
  `declare --here` without `--what` says it too, instead of "what is missing"; `put` names the source and `keep check NAME`.
- The git lines that `keep` prints mean one folder, also when its name has `*`, `?` or `[` in it. Before, `to commit:` and the line that
  takes originals out of git could take in the folder of another project.
- `add -- COMMAND` whose output is refused because a source cannot be read ends with exit 4, as `put` does; it was 1.
- `docs/format.md`, moving old arrivals into a project by hand: followed to the letter, it left out the arrivals of `--nothing` and those with only a
  list of names, brought files of other folders along, and its last step passed with an arrival forgotten. Mended, with three commands that show what did not come.
- The skill and the README say that `git clean -fdx` deletes the originals of a project, and that no clone has them.
- `latest --since` gives a file again that went back to an older version since. It gave nothing, exit 0. The list of a source of rows
  leaves out no object any more of which only a row went back: `latest SOURCE OBJECT --since` had the row, the list not the object.
  With `--to` an object in which nothing is new makes no empty file.
- `latest` says of a list too, also with `--refs` and `--json`, that the newest version of a file is doubtful and the one before it is given.
- `add` and `put --under` refuse the name of a kept file as a new folder, as after pasting a whole citation, and name the folder
  and the `--name` for a new version. Before, `W-1/a.txt/b.txt` was stored beside `W-1/a.txt`, and `latest --to` could not write both out.
  So is the old name of a file that has moved into a project. A folder that is there already is not refused, nor a name in a source
  that cannot be read; a file that became a folder is stored by handing over the folder whole.
- A citation whose `keep:` was left out is opened by `latest`, also as `PROJECT:TASK/file sha256:...`. Where only the name of a source can
  stand, `ls`, `check`, `diff`, `put` and `add` answer a citation, `SOURCE/NAME` or `PROJECT:TASK/file` with the command that does it.
- `check` notes a `config.yaml` that names no zone: its days are then other days on a computer elsewhere. The note has the line to add.
- `declare --here` where a `.keep` is already exits 1 and names what it was given and did not use, such as `--zone`; before, it said nothing.
  With `--json` it answers with JSON there too. `--zone Local` is refused.

## 0.10.0 — 2026-12-28

- A folder for large files (`large: at`) that another project uses is refused also when that project has the same name, on another
  computer or declared earlier on this one, and when it is the `.keep` or folder of a source. Before, the arrival with the same
  number was moved aside to `left-...`, and the other project had lost its files; or both were mixed. Nothing was deleted: what
  lies in `left-NUMBER-...` below `at` may be of such a project.
- After a put that was killed, its large files are known by a file beside them, `.incoming/NUMBER.of` below `at`, and are moved aside by the next.
  Left by an earlier version, they are refused, with what to move where.
- `put --dry-run` refuses what `put` would refuse about a folder for large files: not there, or not of this project.
- `put --dry-run --refs --json` says on standard error what each file would be called, as without `--json`; before, nothing did.
- `check` without a name, run inside a project that has no problem, says so when it fails for other sources, and names
  `keep check PROJECT`. It is a line on standard error, not there with `--json`. What is checked and the exit code are as before.
- `check` inside a project that is not on the list notes that from another folder nobody sees it, with the command that puts it there.
  A source that dropped off the list, but whose folder or link is still under the root, is named with that command, or
  the line for `sources.yaml`, by `check`, `ls`, `latest` and `diff` too, not only by a `check` of everything.
- `check`, `ls` and `latest` of a source of which a folder moved into a project (`was:`) say where it went, also when its folder is
  gone and its line is not. Before, only `latest` and `diff` of a file in it did.
- What `keep` did not put into the folder of a source: each is told what to do with it. Only a second copy of `config.yaml` is
  called one; other things are to be moved out, and notes on a `.keep` can stand in its `README.md`. From the second on
  the problem has their number, so a new one is not hidden behind an old one.
- `latest` gives the rows of a chat again whose first arrival is void when they were handed over again since. It gave
  nothing for that chat, exit 0, in the list and with `--to` too, although `latest SOURCE 'OBJECT#ID'` had the row. A chat of which all
  is void is not there now, exit 4, instead of empty.
- `latest --since` gives a row again that went back to an older version since. It gave nothing, exit 0.
- `latest` says when what was asked for is only in an arrival that is void, which one and why, and no longer just "holds nothing".
- `put` and `add` by the name of a source that is off the list and has moved into a project say so; before, they proposed to declare
  that source anew.
- When the `config.yaml` of a project is lost and its records have only the text of a source that was moved in, `check` says to take
  it from git or a copy, and no longer offers that other text.
- `--help` says what the `.keep` of a project is, how to store into it, and what `was:` in its `config.yaml` means.
- `put --help` no longer says that `--under` can be left out where a branch or folder names a task: that is refused, and was.
- `docs/format.md` says how to move old arrivals into a project by hand, step by step. The skill says what `was:` means, what to do
  after such a move, how to declare a source of rows, and how to see what is not in git yet.

## 0.9.0 — 2026-12-28

- `check --citing` takes everything that stands together under a label for its citations: up to an empty line (unless
  what follows is indented under the label), a heading, or the next point or row of the same rank. Before, a citation further down than the third line was not shown with the
  lines that use the label, and that was not said; the first row or line behind a heading counted for the label above.
- `[k1-k3]`, `[k1 – 3]`, `[^k1]` for `[k1]`, and a definition such as `[k1, k3] keep:...` are understood. A range counts
  only when both its ends are labels of that text, and not in code; with one such end a note says so; a wiki link `[[k1]]` is no use of a label any more.
- `add --must-say $'\nTEXT\n'` asks for a whole line: a line break at the beginning of the text is also the beginning of
  the output, and one at the end also its end, or that of a line of Windows. A text with `^` or `$` that was not found
  gets a note that says so.
- What a command wrote to standard error is one note, right before the line to cite, and says that it is kept too.
- `check --refs-in` notes when a project that an old name moved to cannot be read, or not whole, as `latest` does; with
  `--json` in `projects_not_whole`. The exit code stays.
- Without `--name`, what a command prints is named by the program, or the script it runs, the files and folders on the line
  that are there, and the host of an address, also inside `sh -c '...'`: `grep-notes.md-1a2b3c.txt`. Nothing
  else of the line goes into the name, neither a word searched for, the path of an address nor any other argument, since names are in `SHA256SUMS`
  and so in git; before, plain words did. The hash at the end tells such commands apart,
  and is longer where the record says that the short one is of another command. It is the same as before, and a
  command whose output is in that task folder already goes on under the name it has there, so `latest`, versions and `diff`
  go on across the change; such an old name can still have a word in it.
- `latest` and `diff` say of a citation with too short a hash that it is too short, and give the whole line it matches.
- `add` notes when a command printed only one row that looks like the names of columns (CSV, TSV), and nothing below it.
- What earlier runs printed and could not be stored is named by `ls` and `check`, no longer after each `add`.
- `put` of more files than it prints lines for (three) says how to get the lines to cite them by.
- The line that takes originals out of git no longer takes the lists of hashes and the rules out to add them again: a list
  that is gone from the disk stays in git, and so does all of them where the project ignores `.keep/`. It adds only when
  there is something that git would take.
- A project whose folder in the repository begins with `:` gets lines for git that work.

## 0.8.0 — 2026-12-28

- `put SOURCE --under PROJECT:FOLDER` and `add PROJECT:FOLDER --source SOURCE`, where SOURCE is no project and PROJECT
  is known here, are refused (exit 2); before, the file went into SOURCE. `PROJECT/TASK` is still a folder of SOURCE,
  and a note says that there is such a project.
- After a folder moved into a project (`was`), `latest` and `diff` by the old name note that the project has another
  version, and its line to cite; `check --refs-in` says when a newer version is in the project. The exit codes stay.
  `latest` also notes how many files only the project has, and what to ask for them; a file that only the project has is
  still exit 4, with the project named. When the project cannot be read, or not whole, a note says so.
- `latest trips:W-1/a.txt` names the command that was meant, `keep latest trips W-1/a.txt`, as with a slash.
- A source that is off the list: `latest` and `diff` by the old name say what to ask the project for.
- `latest --to` gives the files the time of the original, or of reading when that is earlier. Before, they had the time of
  writing, and `put --taken file` took an old version for the newest.
- `latest` and `diff` name a folder or file that differs from what was asked for only in spelling (`W-0204`, `w0204`), and
  `put` and `add` say so when they begin a new folder beside one. Nothing is redirected.
- `diff` says again when something of another computer is missing, so something newer may have been stored there.
- Originals that git has already, as after `git add -f`: `check` says that, and the `git rm --cached` that takes them
  out and leaves them on the disk. Before, it said that `.gitignore` was changed, which it was not.
- A citation of something void names the arrival and the reason, in `check --refs-in` and in `latest`, and
  `config.yaml` where that is the file. `latest REF --json` said that there was no file under that name. The reason is
  also in `check --refs-in --json`, as `void`.
- A row that is only in a void arrival was taken for good once any later arrival had seen a row of that object again.
- `declare --here` ends with a `to commit:` line (`to_commit` with `--json`): as long as git does not have the
  `.gitignore` of `.keep`, `git clean -fd`, run twice, deletes the originals.
- `ls NAME` says why it could not look. When a project of that name lies below `look-in`, `ls`, `check`, `latest` and
  `diff` say where, and how to put it on the list.
- A project that dropped off the list is one problem of `ls` and `check`, not two, when it is found both below `look-in`
  and by its link.
- `--help` names `declare --here` and `check --refs-in`; the README of a `.keep` says why `record.json` is not in git.
- When `.last-1000` was gone, damaged or behind, the loss of the newest arrival that was moved in did not show. Now
  `check` rings, with the line that writes it again; for the first day, while it may still be synced, it is a note.
- A changed record of the newest arrival that was moved in rings at once, not after 24 hours.
- A changed record rings also when its list of files is only in the cloud.
- `check` says how many files it could compare with nothing because record and list are only in the cloud. `--json` says
  in `notes` what is only in the cloud or not here whole yet, and the text says it beside a problem too.
- A large file on a disk that is not attached is no longer called missing while its record is only in the cloud.
- `check` has a note, with the line to add them, when lists of hashes are not in git after more than a day: `git clean -fd`
  would delete them. For a list that is gone it gives the line that writes it again.
- The line `to commit:` works from any folder: it always names the repository, `git -C /path/to/project add -- ...`.
- The main checkout is found when it is a sparse one; before, a linked work tree of it was refused.
- A project called `failed`, from before 0.7.0, can be put on the list of a new computer. A new one is still refused.

## 0.7.0 — 2026-12-28

- **The output of a failed command is stored under `failed/`, and the line to cite it is written differently.**
  What `keep add W-1 -- COMMAND` stored as `keep:SOURCE/W-1/page.txt` when the command failed (exit, signal,
  timeout, no answer, `--must-say` not found) is now `keep:SOURCE/failed/W-1/page.txt`, with its `.stderr` and
  script, as when it is handed over. A folder that begins with `failed/` does not get it twice.
- Old arrivals are not renamed. Their citations open as before, and they are still known to have failed.
- `latest SOURCE W-1/`, `--to` and `diff` no longer see failed runs under `W-1/`. `latest SOURCE W-1/page.txt`,
  where only failed runs were, gives nothing (exit 4) and names `failed/W-1/page.txt`.
- `explained` in source.yaml does not move an output out of `failed/`: ask for it there.
- `add --must-say` shows the line it found, and hides it when it holds a login. In a long line only the part that
  is shown was looked at, so a value could be shown whose name stood further left, or on a line before. Now both are.
- `declare --here` refuses in a git submodule: `git submodule deinit` would delete the originals. One that has a
  `.keep` already goes on, and `check` has a note on it.
- `declare` of a source that is no project names the projects that are here, around the current folder, below
  `look-in` or on the list, and how to store into them. It is declared all the same.
- An old citation of a file that has moved into a project holds when the arrival it came from was voided in
  its old source, as long as the project has it whole; the note says why it was voided.
- `..` in a folder is refused: `health:lab/../x` lost the name of the project and was stored where one stood.
  Blanks around the names of a folder are taken out, so `"W-0001 "` is asked for like `W-0001`.
- Of two files with one name and the same bytes the newest is kept, whatever their order, and the answer names
  the time that was left out.
- A file that came back far too small is marked by its own last version; before, a newer file of another name
  was enough to pass it over. `put` and `add` say when what was stored is not the newest version.
- `--taken file` with a time that is still to come says that the time of storing was written down.
- Work trees of a repository made with `--separate-git-dir` in a folder called `.git`: the folder around it is no
  longer taken for the main checkout, so nothing goes into the project around the work tree.
- In a work tree whose main checkout cannot be found, a source or project that is named (`--under house:lab`,
  `add house:lab FILE`) and is on the list takes files again. What is not named is still refused, and so is, in a
  work tree of a bare repository, the project of that work tree itself.
- An arrival whose record is only in the cloud and cannot be read here is said to be that; before, it was called
  damaged after 24 hours. Its files are looked at all the same: what is lost or changed rings, and so does a record
  that could not be read for 31 days.
- Records are read eight at a time. Where they are only in the cloud, each took a second, one after the other.
- `failed` is no name for a project: `declare` and `failed:W-1` are refused.

## 0.6.3 — 2026-12-28

- **A project whose git repository is on another computer can be stored into.** Where `.git` is a file that names
  a folder which is not on this computer (it came with a synced folder), git answers nothing, and `put`, `add`
  and `check` refused every project. Now `keep` goes by the `.gitignore` it wrote into `.keep`, and says so.
  That file has to be the very same, byte for byte; missing, changed or a link, nothing is stored. A repository
  that is here and does not answer is refused as before.

## 0.6.2 — 2026-12-28

- **`add` replaces `run`**, and also takes files and standard input: `keep add PROJECT:TASK FILE...`, `... -`,
  `... -- COMMAND ARGS`. The first word is always the folder, `.` for none; `--source NAME` names a source that
  is no project. Standard output holds only the lines to cite, and a failed command prints none (exit 3).
  `keep run` runs nothing and says so. Write an old line anew:
  `keep run --under trips:W-0040 -- CMD` is `keep add trips:W-0040 -- CMD`;
  `keep run notes --under fees -- CMD` is `keep add fees --source notes -- CMD`;
  `keep run notes -- CMD` is `keep add . --source notes -- CMD`.
  Leave `--refs` out. There is no `--covers`: a source with periods takes `put`.
- **A date that nobody looked at says so.** `--taken file` is recorded as `taken_from: file`; each file goes by
  its own time, not by the newest of all; the answer, `latest` and `ls --arrivals` say that it is only the time
  of the file. For what was stored before, `latest` says "perhaps" where the times are the same. Rows, and
  files with `--covers`, are refused when they are from different days.
- `Health:W-0009`, `Health/lab` and `health: lab` go into the project `health` too. Any name before a colon is
  that of a project, and one that is not there is refused; before, it became a folder where one stood.
- A task number alone is asked for in every spelling (`w-0040`, `W-0040-doors`), and also when `--name` or a
  folder handed over brings it.
- What is kept by hand and does not say where it is from, or who stored it, is stored, and a note says so.
- Work trees: originals that an earlier build left in a linked git work tree are a problem in `check`; nothing
  goes from a work tree into the project around it; repositories made with `--separate-git-dir` work.
- `check` rings when a record names an arrival of another computer that is not here.
- Large files: `outside` in a record and no `large:` anywhere is a problem; outside `/Volumes`, a missing folder
  for large files is a loss; one that git would hold in plain text is refused. git is seen through a link.
- After storing into a project, `put` and `add` give the line that adds to git what is new there
  (`to commit: git add -- ...`, `to_commit` with `--json`).
- A task that the tracker of the project (`.work/items/`) does not have is stored, and a note says so
  (`no_task` with `--json`).
- `latest` finds the citation in a line pasted whole from a note. `put --under PROJECT:TASK` with `--list` or
  `--saw` needs no source beside it.
- Two files of one name in one call are one when their bytes are the same, and the answer says so.
- `check --refs-in` says how many lines quote the original, because it does not compare the words.
- A switch that a citation does not take is named, with the line that works. What earlier runs left behind is
  said last. A new `.keep/README.md` says what 1000, `.lock` and `.last-*` are, and how to find a task without
  the program.
- An old citation of a file that has moved says when there is a newer version.

## 0.6.1 — 2026-12-28

- **Originals of a project that are gone are lost, not on their way.** After `git clean -x`, or in a fresh
  clone, `check` said "not here whole yet; the rest is ok" and exited 0 for a day. Now what this computer
  stored, and what was moved in (numbers that begin with 1000), rings at once, and a project of which no
  original is here exits 4. Only what another computer stored has 24 hours to arrive.
- `--under life:model-y` and `--under life/model-y` go into the project `life` from anywhere. Before, only a
  task number was understood behind the name, and other folders were stored where one stood.
- The docs say where the number of a computer is kept, how linked git work trees are treated, and that rows
  that must stay are compared line by line.

## 0.6.0 — 2026-12-28

> **Before you upgrade:** hand over the files you only pointed at (`put --pointer`), while they are still
> there: `keep` no longer knows pointers, their citations stop opening, and an arrival with only pointers
> whose file is gone no longer rings.
> **After:** delete every `logins:` line from a `source.yaml`, or that source is refused (exit 4).
> `places.yaml` is no longer read: give each of those projects a `.keep`, and say tasks whole.

- A project can carry its own source: `keep declare NAME --here --what ... --who ...` makes `.keep/`. Several
  computers may store at once, and git holds the rules and hashes. New in its `config.yaml`: `was`, `large`,
  `closed`. See [format.md](docs/format.md#a-projects-own-keep).
- A project's `.keep` is the one of its main checkout: `git worktree remove` takes no originals with it.
- A task is said whole, `--under ledger:W-0129`. A number alone is never stored: exit 2, with lines to copy.
- `sources.yaml` takes `~`, relative paths, `look-in` and `{folder: ..., large: ...}`; `source.yaml` takes
  `stays: here` or `only-here`: such files, and whole rows of such chats, go into no project.
- What cannot be read now (disk away, only in the cloud) is "not read", neither good nor lost; in a project
  a problem after 31 days (`not-read`).
- A record says its `format`, and one from a newer `keep` is not guessed at (`newer-format`). Marks are codes.
  `--nothing` is always written down.
- A name that could not be cited is refused. `--taken file` dates old files by their own time.
- `ls --json` and `check --json`: new `in_project`, `outside`, `not_read`, `stays`; `latest --json`:
  `same_bytes_failed`. `check --refs-in` names the files that are no text.
- **`keep` no longer looks for logins in what it is handed**: `logins` and `--not-a-login` are gone. Run a
  scanner. The command line of `run`, `--must-say` and `--note` are still looked at.
- `put --pointer` and `--until` are gone, and the codes `pointer-gone` and `pointer-changed` with them.
- `run --ok` is gone: any exit code but 0 is a failure. Where 1 is an answer:
  `keep run notes -- sh -c 'diff a b; [ $? -le 1 ]'`. What was stored with `--ok` is read as before.
- `--must-say` takes joined words as one (`known` is not in `un_known`), and shows the line it found.
- Bytes that only a failed command printed say so under any name.
- A missing file, a missing source or a command without `--` is answered with the line to write.

## 0.5.7 — 2026-12-27

> **`keep` no longer refuses private keys, cookies and tokens by itself.** A source without `logins` in its `source.yaml` stores what it is handed and does not look for logins, so it does not
> warn of them either. For what 0.5.6 did, write `logins: sure` there (0.5.6 and older call that file invalid and exit 4); `logins: strict` is as before. If you leave it out, run a scanner such as
> [gitleaks](https://github.com/gitleaks/gitleaks) over the folder of `keep` yourself, from time to time and before you copy it anywhere. A login on the command line of `run`, or in a `--note`, is refused as before.

Less to decide before something is stored:

- `places.yaml`, beside `sources.yaml`, says which source and folder belong to a place: `~/projects/taxes: {source: evidence, under: ledger}`. There `keep put page.html --under W-0137` is
  enough, and the answer says what was added. Without `--under` the number of the task comes from the branch or the current folder. Where that is not sure, nothing is stored and the folders are named.
- `put ... -` and `run` need no `--name`: standard input is named by its address or the time, the output of a command by the command. Such a name ends in a few letters of a hash, so that two pages or two commands never share one, and leaves out what may be a login or a mail address.
- `put` and `run` give the line to cite by at once, for up to three files, on standard output after the answer. `--refs` prints only the lines, as before; `--json` is unchanged.

What looked right and was not:

- The same bytes under a new name are cited by the new name. The line had the first one, which could be that of a failed command.
- `run --must-say 'known: 21'` is not content with `unknown: 21`, nor `rows: 5` with `5k`; a day with its hour behind it, a colour or the beginning of a hash is still found.
- `run` that prints only 0 says that a wrong word, folder or encoding gives that too, unless `--must-say` asks for something.
- `check --citing`: a label that stands for two things in two sections of a file is no longer mixed up, and where it is not clear which one is meant the line is shown; code (`row[1]`) and links are no labels; `【k1】` is one, and so is a citation right below a label.
- `declare` says when `quiet` is shorter than `every`, which rings at the first "nothing".

Easier to read:

- A source whose name is misspelled: "Did you mean ...?" comes first.
- `check --citing` counts places in records (`.jsonl`, archived `.json`) instead of printing them; the `grep` it ends with names no folder twice, looks for the folder where the file is called `page.html`,
  and for other names from the same address and the words quoted behind `says`.
- "Nothing" for a day is on record in plain words; the two ways to explain a long silence are on two lines; `every is none` is said once, by `declare`; a command that ended well and lacks a text is "NO ANSWER: exit 0, but ...".

## 0.5.6 — 2026-12-27

- `keep --version` of 0.5.5 says 0.5.4. This one says 0.5.6, and is otherwise the same as 0.5.5.

## 0.5.5 — 2026-12-27

- `check --refs-in FOLDER`, with and without `--citing`, waited for ever when a hidden named pipe lay in the folder, such as the `.env` that 1Password makes; to open one also asks 1Password for what is in it.
  Pipes, sockets and devices in a folder are not opened any more, hidden or not, and `--citing` counts them among what was not looked at. The `grep` it ends with leaves them out too. 0.5.3 and older wait as well.
- `run` said of output that earlier runs left behind only how to delete it. It may be of another session, and the only copy; that is said now.

## 0.5.4 — 2026-12-27

> **First bring every machine that reads a source to 0.5.4, then write `quiet` (for files) or `logins` into its `source.yaml`.** An older `keep` calls such a
> `source.yaml` invalid: it stores nothing there, and `check` exits 4 for that source, never green. Sources without the two work with both.

**The door now has two answers, and that changes what it does by default.** What is a login beyond doubt is refused: private keys, a browser's cookies, headers with a login in them, and
tokens whose form is known (GitHub, AWS, Slack, OpenAI and others) behind the name of a login. A field that is *only named* like a login (`api_key = ...`, `password: ...`) used to be refused too;
**it is stored now**, with a warning, its name on record (`may_hold_login`) and a note at every `check`; the exit code is 0. Nearly everything that was refused for its name alone was an example or the number of a page, and the original was lost.
A known token in the middle of a text, which was stored without a word, is stored with that warning. To have all of these refused, write `logins: strict` in the `source.yaml`. The same holds for what `run` stores and for its script;
a login on the command line of `run` is refused as before. SECURITY.md says how to take a login out again. A Google key (`AIza...`) in a web page is stored with a warning, elsewhere refused. New refusals, of what was stored without a word: a private key inside a string or a program; a token of a known form as the whole value of a name that ends in `token`, `key` or `secret`
(`GITHUB_TOKEN=ghp_...`); cookies as a browser's extension exports them, and a Netscape file that does not begin with its headline; a login in a header or cookie of a copied `curl` command; `auth` in the settings of docker and npm.

From a list of 22 gaps that somebody who used it wrote down:

- **Files that are looked at every day, and often have nothing new.** Declare `quiet: 3d`, and `put --nothing --covers 2026-12-27` stands for that day.
  For longer than that it rings: a collector whose login has run out says "nothing" as well. See `docs/format.md`. A source without `quiet` works as before, and `put` says how to add it.
- `put --saw LIST --taken TIME`, for a list that was read a few minutes ago. A list older than the last one is refused.
- `put --name NAME FILE`, also for rows: `--name chat-ann.jsonl export.json`, or `-`.
- Rows with a time such as `2026-12-25 17:06:00 PST` are read when that is what the zone of the source is called then. Rows kept before, marked as without a time, get theirs now; the mark stays until it is explained.
- `check` says how many names on the list of `--saw` were never handed over; what to do when the folder of a source is gone; and, when all that was put is old, that somebody has to look now.
- `put` says when a new version has no note `from` and the one before it had one. It is not taken over: the address may have changed.
- `put --dry-run --refs` shows the line by which a file would be cited, on standard error, and nothing on standard output.
- `declare --json`. `keep --help` names `KEEP_ROOT` and `KEEP_SOURCES`.
- Logins: `ticket=ST-...` and `TGT-...`, `<br/>password = "..."`, and a random value one level below a listed field count as named like one. No longer: `not_sent` and the like, `token: 1password`,
  a value that is only markup or a placeholder once its escapes are undone (`api_key = &quot;sk-your-key&quot;`), and an HTML page of one line with "token" between two commas.

What was called good and is not, or got lost:

- `check --refs-in FOLDER` with no citation in it said nothing at all, with exit 1, when a small hidden file (`.gitkeep`) or a link to a folder
  lay in it, and with `--json` always. It is said now; with `--json` in a last object, `references` 0 and a `note`. The exit code stays 1; `--json` tells it from a bad citation.
- `run --must-say '0 rows'` was content with `10 rows`. A text that begins or ends with a digit now has to stand where the number does; `1.0`, `1,000`, `1_000`, `1e6`, `1e-6`, `1’000`, `0x10`, `-5` and `.5` are one number.
- What a failed command printed and `keep` had refused is not taken by `put` under its own name any more, only under `failed/`, also when the command to hand it over is not the one that was given.
- `run` with a token of a known form anywhere in its command line, and `put --note` with one, are refused: both are written down.
  So in a line of CSV `id,5` is not found in `id,5,100`: ask for more of the line there.
- Output of `run` that was refused and then handed over:
  - it counts as read when the command ended, to the fraction of a second. It was cut to the second, and could end up behind an older version of the same second;
  - it keeps the command line, and the place and hash of the script, as notes (`command`, `script`), and no `origin` in a folder that is to be deleted.
    `run.json` beside the output has them for `put`; they are not printed, since the door does not know every login;
  - when the command failed, `latest`, `diff`, `ls --arrivals` and `check --refs-in` say so as they do for what `run` stored itself, and `latest NAME` says when it has failed since.
- `check --citing` for a row or a file no longer counts a line that names only its object or folder (`keep latest mail messages`). Such lines are told in one note, and do not make the exit code 0.

`check --citing` also finds, and says which it is:

- the lines that use a footnote, `[k1]` or `[^1]`, when the citation stands behind that label in the same file;
- a number out of its name that stands alone, such as that of a mail (`gmail:<id>`): the ID of a row from 8 characters on, or 12 and more hex digits in the name of a file. Not one that begins with a date, nor inside the citation of another original;
- the address it came from (`--note from=https://...`), with or without `https://` and `www.`; with another query it is another page;
- a citation that is cut short with `…` or `...`.

It names other bytes that came from the same address. What was not looked at is said in a few short lines, `.work` first, and in the first sentence when nothing was found; pictures, PDF and the like are
counted by kind, except one beside a file that cites the original. It ends with a `grep` to copy, which looks into hidden folders too. Two empty files are no longer "the same bytes".

Said more clearly:

- `run --refs` with an empty output says why there is no line to cite it by, and what to do: let the same command also find something that must be there.
- A refusal says first how to delete the output, then how to let it through, and that failed output does not take the place of a good one.
- `run` reminds of output that earlier runs left in the folder for temporary files.
- `keep latest t/a.txt`, or a citation without its source, is answered with how it is written.
- A login behind a literal `\n` on a command line is named `password`, not `npassword`.
- "files that cite nothing" is only a number.

## 0.5.3 — 2026-12-27

- `check --citing REFERENCE --refs-in FOLDER` lists every place that cites an original: file, line, text. For a correction that has
  to reach all of them. With a hash: those bytes, also under another name. Without: every version, and all rows of an object.
  It looks for the name and for the hash however they are written, also as JSON, HTML, links, mail or Markdown escape them, and says so when a place
  has only one of the two, or only the folder or object it is in. A name cut short, or source and name in two fields, is not found.
  When some of what the source keeps is damaged, it says that a version may be left out, and the exit code is 4.
  Not found is exit 1, and is not called "cited nowhere": it says in how many files it looked and what was passed over: hidden folders, PDF, base64 mail, links. What repeats a thing without citing it is not seen.

What was called good and is not:

- A row cited under the wrong object (`bob#7` for a row of `ann`) passed when id and hash were right. It is bad now, also when no
  object has that name; the answer gives the right line.
- A row that only a void arrival holds is bad, as a file already was.
- `latest REFERENCE` says when the bytes are only in a void arrival. It still gives them (not `--json`, which has nothing to say about it).

`put` and `declare`:

- About a period, `put` says what `check` will make of it: the first period that known bytes prove does count, and one that was
  read before it was over counts up to then. The rules are the same as before; `docs/format.md` now has them in full.
- A row without a readable id or time: `put` says which file, by its place in the line, which line, and what is missing. No name, no value.
- Times with an offset in digits are read in all the usual forms: `-0800`, a space in place of the `T` or before the offset. Not `PST` or
  `12/11/2026`: each has more than one reading. Rows that are stored already
  are read this way too. An arrival that was marked for them stays marked until `explained` says why it is right; where that
  is said already, their times count now, so `check` can show a hole or a silence that nobody saw before.
- `declare` for a source whose folder is gone says to attach the disk or put the copy back first, and how to begin anew only when it is lost.

`run`, when what a command printed is refused (a login in it) or cannot be stored:

- **What it printed is no longer thrown away.** The answer says that the command did run, how it ended, that nothing was stored
  and that there may be a login in the output, and names the folder where it lies, with a command to hand it over and one to delete it.
  The folder is for this user only, under `TMPDIR`; when that is in a source, in the current folder or in a git repository, the
  output is not kept, and the answer says so. **A login in it lies there in plain text until it is deleted.** Until now the output was gone,
  and the advice was to hand it over. With `--json`: `ran`, `output`, `put` and `delete` beside `error`. The exit code is still 1, and nothing can be cited.
  Output of a command that failed, or that could not be written down whole (a full disk), comes with a command that says so
  (`--partial` and a note) and puts it into the folder `failed/` of the source, so that it does not become the newest version of a good answer.
  The command also gives the time of the run (`--taken`), so what is handed over later does not count as newer. Whoever stops `keep` while it waits for another one is told as well, also with Ctrl-\.
- A `--name` too long for a file, or one that keep passes over (`.DS_Store`), is refused before the command runs.
- A folder that cannot be written to is found before the command runs, and a reason in `--not-a-login` is held against the
  script only, as documented, not against the output.

The login door:

- Four times as fast as in 0.5.2, and faster than 0.5.1.
- No longer refused beside a longer name: a path to a key, where a secret is kept (`arn:`, `vault:`, `env:`), one that is masked or cut short,
  a type in a program (`Uint8Array`, `[32]byte`). Nor a first line such as `import os, token` or a sentence, which was taken for the head of a table.
- `--not-a-login` takes a name with `_` or `-` at its end, as it is printed.
- `--not-a-login FIELD=WHY` with the word WHY itself is refused: it asks for a reason.
- For a longer name such as `db_password`, all of a value has to look like a path, a type or a mask; one that only begins like it is refused.
- JSON in a string is also looked into when the string stands in a list.

`docs/format.md` has the ways to say "I looked, and there was nothing new" for a source with periods.

## 0.5.2 — 2026-12-27

- `check --refs-in`: a broken citation no longer passes in silence beside a good one. `Keep:`, `keep：`,
  `keep: name`, a source in capitals or a name without `keep:` in front of a hash is read as somebody
  meant it, and is bad; a name without a hash is pointed out in every form, also when it is cited in full elsewhere.
- It names the first five files that cite nothing, and says "there is no citation in it, so there was
  nothing to check" where it said "holds no reference". The exit code stays 1.
- In a folder, hidden folders were passed over without a word, so `--refs-in .` left out all of `.work`. They still
  are, and the last line names them, and hidden files that may cite something (not `.git`); with `--json` a last object, `hidden_not_read`.

`put` says when the bytes were kept before with other notes: `latest` goes on showing those.

`run`:

- `--must-say TEXT`, again for more: when standard output lacks one, the command counts as failed: exit 3, and
  no line to cite the output by.
- `--ok 0,1`: exit codes that are an answer too. Programs before 0.5.2 take such a run as failed.
- The script on the command line is kept too, as it was before the run: the program itself when it is a text
  file named by its path, or the first file after `python3`, `bash`, `node` and the like, also behind `uv run` and `env`. It is in
  `run.script`, not among the files that came in. Above 1 MB, or no text: only its place and hash.
  **A login in it is refused, and nothing runs**, in the shapes that are refused in a file or on a command line; `--not-a-login FIELD=WHY` lets a wrong guess through.
  No file is taken when the line moves to another folder first (`ruby -C`, `uv run --directory`).
- `--must-say` and the arguments of the command are taken byte for byte; what was not UTF-8 was changed on the way.

`latest`:

- It refuses to write what is no text (exit 2) when standard output and standard error are the same place, as in
  an agent's shell. `> FILE`, a pipe and `$(...)` work as before; `> FILE 2>&1` does not, nor does a
  caller that joins the two.
- `--to` says of each file that is only pointed at where it is, or was.

The door sees more logins, each only when the value looks made up (letters and digits, no word, address or program text):

- Names that end like a login: `accessKey`, `disposable_login_token`, `X-Auth-Token`, `aws_secret_access_key`, `db_password`, and the
  last part of a name with dots, `spring.datasource.password`. Not `file_token`, `next_page_token` or `ticket`.
- JSON inside a string of JSON, up to three deep.
- In a text, `--token=...`, `--db-password ...` and `curl -u NAME:PASSWORD`. A command whose output or error has one is not stored.
- `--not-a-login` takes these names too, as `keep` prints them.

`keep search`, `find` and `grep` do not exist, and now say how to search.

## 0.5.1 — 2026-12-27

**`check --refs-in` called bad citations good.** Some lines that passed will now fail:

- Name and hash have to belong together. Before, a row could be cited with the id of another, and a
  file with the name of a source that never had it. `latest` refuses such a line too, and gives the
  right one. A source that is not known here may have been renamed: that still passes, and is said.
- The answer for a line no longer depends on what else is checked with it.
- What looks like a reference and cannot be read (`sha-256:`, `(sha256:...)`) is a bad one. A hash that
  an editor moved to the next line is read. A name without a hash is pointed out, exit 0.
- A link to a folder, inside a folder that is checked, is named; it is not looked into.
- It also says when a cited row has a newer version.

`run`:

- Exit 0 with nothing on standard output, but something on standard error, now counts as failed: exit
  3, and it does not replace a good version. What 0.5.0 stored that way is read the same.
- It says how many lines and bytes came, and shows the first lines of standard error.
- An empty output gets no line to cite. The output is cited by the name you gave it, also when the same
  bytes are kept under another.
- The folder it ran in is written down (`cwd`).
- A failure is said in plain words, with whether a good version is still there.
- A switch that `run` does not have, such as `--dry-run`, is refused; it was run as the command.

Other:

- **With `--refs`, `put` and `run` print only the lines to cite on standard output**; the line
  `arrival N: ...` goes to standard error. A script that reads it there with `--refs` has to change.
- `diff SOURCE NAME` tells a version that was read again and is unchanged ("the same: seen 3 times", exit 0) from
  one that was read only once (exit 4). Two references to the same bytes say "the same". An empty
  side is called empty. When the newest version is marked, it says that and does not call the rest the same.
- `latest` that finds nothing says where the same last name is in another folder.
- More logins are seen: `curl -su`, `mysql -p...`, `GITHUB_TOKEN=...` on the command line of `run`; a line
  of JSON inside another text, a YAML list, a private key in a file.

## 0.5.0 — 2026-12-27

- `run SOURCE --name NAME -- COMMAND ARGS...`: runs a command and stores what it printed,
  with the command line and how it ended, for a source of files. A command that fails is
  stored too, with exit 3; it is no look and does not replace a good version. A command line
  with a login is refused before it runs. The command has no terminal, so it cannot ask.
- `put --not-a-login FIELD=WHY`: when the door refuses a value that is no login, that one
  field can be let through for this hand-over. It is written in `record.json`, and `check`
  shows it as a note every time. A cookie file is never let through.
- Versions before 0.5.0 read what is written now, but do not know that a command failed: their
  `latest` may give you its output. Update every machine that reads the same store.
- `diff`: what differs between two references, or, with `SOURCE NAME`, between the newest
  version and the one before it: lines for text, added and changed rows by id. Exit 0
  the same, 1 different, 4 it could not be compared.
- `put --dry-run`: says what this would do, with the exit code it would have, and stores
  nothing. With `--refs` also what each file would be called.
- `ls SOURCE --arrivals`: one line for each arrival: when, by whom, how much came, and what
  is marked, void, or the output of a command that failed. With `--json` too.
- `latest SOURCE FILE --to FOLDER` works for one file. `latest --json` gives times in the
  zone of the source, and the command a file is the output of.
- With `--json`, an error is `{"error": ...}` on standard output, beside the text on
  standard error. `check --json` on a source is as before: a problem has its code there.
- `ls` lines up when a name has Chinese letters.
- When `source.yaml` is gone, `check` says which arrival wrote its text down.
- `check --refs-in` takes many texts at once: `--refs-in reports/*.md`, a folder, or `-` for
  standard input; one that cannot be opened no longer stops the others. `--json` gives one
  object per text.
- It no longer refuses a line that only shows how to write a reference (`keep:notes/<name>`),
  or one where a mention of another stands before it on the same line.
- **It now fails on a reference whose hash is cut short or mistyped.** Before, such a line
  was passed over in silence.
- **The door now sees a login behind `Authorization: Bearer`** (or `Basic`, `token`, `ApiKey`), behind a
  short cookie in `Cookie:`, and in what `curl -v` prints. Before, these were stored.
- Fewer false alarms at the door: masks (`********`, `sk-xxxx`), words that stand in for a
  value (`changeme`, `[REDACTED]`, `required`), placeholders in JSON as in text, and a
  cursor or a name under `token` are no login. What was refused for a real value still is.

For whoever used one of the trial builds 0.3.5 to 0.3.18, which were never released:

| there | here |
| --- | --- |
| `keep due` | `keep ls --json \| jq -r 'select(.next_look) \| [.next_look, .source, .who] \| @tsv' \| sort`; what is overdue: `keep check` |
| `keep status` | `keep check --json \| jq -s '{sources: length, problems: (map(.problems[].code) \| group_by(.) \| map({(.[0]): length}) \| add // {})}'` |
| `keep log SOURCE` | `keep ls SOURCE --arrivals` |
| `keep run --shell 'a \| b'` | `keep run SOURCE --name NAME -- bash -o pipefail -c 'a \| b'` |
| `keep run --if-changed` | leave it out: the same bytes are not stored twice |
| `keep run --propagate-exit`, `--allow-exit` | exit 3 when the command failed; its own code is `run.exit` with `--json` |
| `keep run --max-bytes`, `--tee` | not there; read it back with `keep latest` |
| `keep diff --from N --to M` | two references: `keep diff 'keep:...' 'keep:...'` |
| `keep diff --stat`, `--lines`, `--handed`, `--json` | not there |
| `check --refs-in DIR --strict`, `--fail-on older` | `keep check --refs-in DIR --json \| jq -e -s 'length > 0 and all(.[]; .bad == 0 and .older == 0 and .error == null)'` |
| `check --refs-in DIR --diff` | `keep diff` on the line it names |
| a login is stored and marked | it is refused; `put --not-a-login FIELD=WHY` when it is none |

## 0.4.0 — 2026-12-27

- `put --pointer WHY`: for a file that is too large to keep or will not last. Only where it
  is and its hash are written down, not the bytes. It can be cited and opened like
  anything kept, as long as the file is there; `check` rings when it is gone or changed.
  `--until DAY`: after that day it does not. When in doubt, keep the file: a pointer
  cannot bring it back. Older programs do not see pointers.
- Core belief 2 now says what a pointer is not.

## 0.3.4 — 2026-12-27

- `put` says it when a file is only in the cloud (iCloud, Dropbox) and has to be downloaded first.
- The licenses of the two libraries are in THIRD_PARTY_LICENSES.
- README: why not git, restic, DVC or git-annex, and what to know before use. Pages for
  whoever wants to contribute or report a vulnerability. The tests no longer depend on
  the time zone of the machine.

## 0.3.3 — 2026-12-27

- MIT license, a README, and it runs on Linux.
- The time zones are in the program: `--zone` works on a machine that has none.

## 0.3.2 — 2026-12-27

- When several `ls` run at once, one of them reads a changed source again and the others
  wait for it.
- `put --list LIST`: several files at once, each with its own address: on each line a
  path, a tab, and the address or `key=value`.
- `put --refs` cites what was kept before by the name it was first kept under, and says
  so, so that one letter has one line to cite it by.
- A value of nothing but x and hyphens, such as `xxxx-xxx-xxx`, is no login.

## 0.3.1 — 2026-12-27

For programs and agents that ask before they fetch.

- `ls --json` and `check --json`: one JSON object per source and line, the same names
  in both. Every kind of problem has a fixed code; `docs/format.md` lists both. What is
  printed without `--json` stays as it was, but for a new last column in `ls`.
- Exit code 4: it could not be done or looked up at all (no such source or object, no
  source declared yet, a list, declaration, folder or disk that cannot be read). These
  were 1 before. **Whoever takes only 0 and 1 from `check` for an answer has to take 4
  too**: it is given when one source could not be looked at, and the others were.
- `ls` takes under a second instead of 40: it gives what the last check of a source
  found, with the date in `CHECKED`, while every file there is the very same one, and
  reads the others again. `check` reads everything as before. `ls SOURCE` lists only that.
- `due` in `source.yaml`, and `declare --due`: how long after the end of a period the
  next one may take to arrive, apart from how often somebody looks. Without it nothing
  changes. keep 0.3.0 and older refuse a source that has a `due`; they read all others.
- `check --refs-in` gives 4 when a source or the text itself could not be opened.
- `latest SOURCE 'OBJECT#ID'` gives one row in its newest version, and says whether
  the object or the id is missing when it is not there. `latest ... --refs` prints
  the line to cite what is already kept: a row, a file, a folder, all rows of an
  object. `--json` also takes a single row or file. A reference without its hash is
  answered with the command that gives it.
- `... | keep put SOURCE --name page.txt -` stores what comes from standard input, for
  a source of files. Nothing in it is an error, and nothing is stored.

## 0.3.0 — 2026-12-27

- `put --refs` prints a line to cite each file or row by. `latest '<that line>'`
  gives exactly those bytes, `check --refs-in report.md` opens every one in a text.
- `put --under FOLDER` keeps things of many hands apart in one source, and
  `latest SOURCE FOLDER/` gives one of these folders back.
- `put --note key=value`, `--by`: where it came from and who brought it. Each arrival
  also records the program and its version, the machine, the path of new files, the
  address macOS noted on a download, and `source.yaml` when it changed.
- `check --refs-in` also refuses a line whose name and hash do not belong together, and
  says when a newer version came in since. A browser's cookie file is refused.
- `latest --since ARRIVAL`: only what is new. `latest --json`, `put --json`.
- `put --saw LIST`: the names of everything that is at the source now, beside what is
  handed over; `--of PART` when the list has only parts. Which names were there on a
  day cannot be found out later. `latest SOURCE --gone` tells what is gone and since
  when, what came back, and what was seen and never handed over. `check` rings when
  a look saw less than half of the one before. Without `--saw` nothing changes.
- A book or a page about programs is no longer refused because its example says
  `client_secret=os.getenv(...)` or `api_key=your_key`. A real value still is.

## 0.2.2 — 2026-12-27

- `KEEP_SOURCES` and `KEEP_ROOT` go together: with only one of them, a trial left
  its source among the real ones.
- `docs/format.md` says how to point at something kept: a name for people and a
  hash that finds it. The program does nothing new for it.

## 0.2.1 — 2026-12-26

- A source of which only parts were handed over so far (`--partial`) shows its
  items and newest moment in `ls`, and `part` before the last look. `check` says
  that nothing says yet that this is all of it. Before, it looked empty.

## 0.2.0 — 2026-12-26

For sources of hundreds of GB, before the first one is connected. The folder of a
source stays as it was.

- `check` and `ls` do not read a file of 64 MB or more again for 30 days after it
  was found whole, while it is the very same file: size, times and inode.
  `check --full` reads every byte. When each was read is remembered in
  `~/.local/state/keep/`, which can be thrown away. Of a source, one check reads
  about 64 GB of them at most, the longest unread first; one that was not read for
  90 days is a problem.
- A source on a disk that is not attached is said to be that, not to be gone.
- The ok line of a source with `from` speaks of the days since then only.
- `latest` hands on large files without holding them in memory, and fails when the
  bytes changed while it read them.

## 0.1.2 — 2026-12-26

- A source with `every: none` that is still empty is no problem.

## 0.1.1 — 2026-12-26

- A source with `every: none` takes files without `--covers`.
- `put` says when files that are kept already do not show that a period is there,
  and counts new versions of files too.
- The first-time hint has blanks instead of an example; `declare` names all that
  is missing at once.

## 0.1.0 — 2026-12-26

First version: `declare`, `put`, `latest`, `ls`, `check`.

- Two kinds of source: `rows` (chats) and `files` (exports, statements, folders).
- One arrival is one folder, moved into place whole; nothing in it is opened for
  writing again. Rows seen again are remembered in `seen/`; `.last` vouches for
  the newest arrival.
- `check` tells three silences apart: nobody looked, a part was not read, and the
  source itself went quiet or a period is not covered.
