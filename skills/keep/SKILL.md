---
name: keep
description: Use when a conclusion rests on something from outside (a web page, a statement, a mail, a chat, a call, a scan, a query result) and must still be checkable later; before fetching something again; when a report cites `keep:` lines; or when earlier material has to be found back. `keep` stores originals unchanged, recognises what it has, says what is missing, and gives a line to cite them by.
---

# keep: the original behind a conclusion

A conclusion is worth what it rests on. `keep` holds that, and gives a line that opens it
again. It knows nothing of tasks, trackers or reports; the folder and the line are yours.

Needs `keep --version` 0.9.0 or later. `keep ls` shows the sources.

## Store it when you have it: `add`

Save the page, the PDF, the JSON answer to a file, then, in the same step:

    keep add ledger:W-0129 page.html --from https://example.org/page     # files and folders
    ... | keep add ledger:W-0129 - --name page.txt                       # text that is in no file yet
    keep add ledger:W-0129 -- COMMAND ARGS...                            # what a command prints

The first word is always the folder; `.` is none. Standard output holds only the lines to cite, one for
each file, such as `keep:ledger/W-0129/page.html sha256:4a67fd1506934744`; all else is on standard error.
Paste the line where the conclusion stands: in the report, or in the task's record. Pass on to other agents
the conclusion and the line, not a retelling.

Say a task whole, `PROJECT:TASK`, from any folder. A number alone is never stored: the answer has the lines
to copy, `(here)` marks the project you stand in. Take the one that is meant; if you do not know whose task
it is, ask, do not guess. No `.keep` yet, and the originals should go with the project:
`keep declare ledger --here --what "..." --who me`. `latest`, `diff` and `ls` take the name always:
`keep latest ledger W-0129/`. In a linked git work tree the originals go into the `.keep` of the main
checkout. Commit what the line `to commit:` names, from any folder; it holds hashes, not originals.

A source that is no project is named with `--source`: `keep add visa/fees --source notes page.html`.

## Before you fetch

    keep latest notes visa/fees/ # what this piece of research has already; "holds nothing" is normal at first

Name the source if you know it. If not, `keep ls` lists them and up to when each goes
(`--json` for scripts). It mostly takes a second, and up to a minute when much came in
since the last check.

No source fits? Declare one, as below.

## The rest about `add`

- The folder is yours to choose: whatever others will look under, always the same way. `a.txt` into `x` is `x/a.txt`; a folder keeps its own name: `fees` is `x/fees/a.txt`.
- Give a file a name that says what it is. A second version may have the same name; the first line still
  opens the first version. Standard input without `--name` gets one from its address or the time.
- Read before today? `--taken 2026-12-26`, or it counts as a look made now. Nobody knows? `--taken file`: each goes by the time of the file, and `latest` says that it is only that (`taken_from`). Copying changes it, so do not write it down as a fact.
- Not sure what it will do? With `--dry-run` a file is not stored, and the answer says what it would be called.
- Something nobody can save (a phone call, a screen): write down what you saw or heard at once, with the
  time, and keep that file. Say in the conclusion that it is your note and not the original.
- Never hand over a login, a token or a cookie file: `keep` stores it like anything else and says nothing. One got in? Change it where it is used, then take it out (SECURITY.md).
- The original stays where it is. `keep` copies; it never moves or deletes.

## What a command printed

    keep add visa/fees --source notes --name hits.json -- sqlite3 -json fees.db 'select * from fee'

It stores the output as `hits.json` (without `--name`: a name made from the program or script, the files and the host of an address, never from its path, a word searched for or another argument, because names go into git; `--name` is there to say more), what went to standard error, if anything, as `hits.json.stderr`, and with
them the command line and how it ended. A pipe cannot see an exit
code that is not 0, or that nothing came but an error; this can. It cannot see a wrong question or an empty
result: the answer says how many lines came and shows the start of standard error, so read the result once.

- Say what the answer must have in it, letter for letter: `--must-say 'Total rows'`, again for more. Without it the
  command counts as failed. Chinese has no word boundaries, so 批准 also passes in 未批准: ask for the whole line, with a line break on both sides: `--must-say $'\n批准\n'`.
  Do not ask for the query word itself: a command that echoes it passes. Any exit code but 0 is a failure. Where 1 is an answer, as for `diff`: `-- sh -c 'diff a b; [ $? -le 1 ]'`.
- A script on the line (`-- python3 -I count.py fees.db`) is kept too, as it was before the run, as
  `hits.json.script/count.py`; not the other files, nor what it imports. Only `keep latest notes visa/fees/hits.json.script/count.py`
  gives it back; lists and `--to` leave it out.
- What printed nothing gets no line to cite, and a 0 is no evidence by itself: a wrong word, folder or encoding gives it too. To cite "no hit", let the
  same command also count something that must be there, and ask for it: `--must-say 'known: 21' -- python3 count.py`, or `--must-say 'KNOWN' -- grep -rn -e KNOWN -e WANTED notes/`.
- There is no shell: for a pipe write `-- bash -o pipefail -c 'a | b'`. Without `pipefail` a failure
  of `a` is not seen; with it, `... | head` counts as failed when `head` stops first, so leave it out there.
- Exit 3 and no line: **the command failed, and its output is stored all the same**, under `failed/`
  (`failed/visa/fees/hits.json`), so it is no version of a good one. The answer says with which exit code and how to read it. Cite it only to show that it failed; for a result, mend it and run it again.
- The command cannot ask you anything (no terminal). It is stopped after 10 minutes; `--timeout 1h` gives it longer.
- A command line with a login in it is refused before it runs: it would be written down.
- "The command did run ... Nothing was stored": what it printed is set aside, so do not run it again just for this. Mend what is named, then use the two commands of the answer: to hand it over, and to delete it.

## What is collected: `put`

A script that collects, a file that covers a period and rows take `put`, which names its source first.
`add` has no `--covers`. Declare a source once (a `put` to an unknown name prints the line, for rows too):

    keep declare bank --kind files --what "monthly statements" --who me --every 31d --due 45d

`--every` is how often somebody looks, not the period of a file; `none` for what is kept as it turns up.
`--due` is how long after a period ends its file may take: without it a late monthly one is reported missing.

    keep put bank --covers 2026-11 --taken 2026-12-26 --refs statement.pdf

Looked, and nothing new came? `keep put bank --nothing --covers 2026-12-27`. That fills the day only when the source declares `quiet: 3d`, the longest
time this is normal; longer rings. Say it only when you got in and saw that there was nothing; if you could not get in: `--failed PART`. No look at weekends: `--every 4d`.

Several pages at once, each with its own address: `--list LIST` in place of `--note` and the files; on each line a path, a tab, and the address (`printf '%s\t%s\n' a.html https://...`).
For rows the name is the object: `--name chat-ann.jsonl`, with `-` or one file.

`put` answers with the lines to cite by for up to three files; `--refs` gives all, and nothing but the lines.

## When a note was wrong

What is kept is never changed. Void that arrival in its `source.yaml` or `.keep/config.yaml` (`void:` and `- {arrival: 12, why: ...}`), put ALL
files of that arrival again with the right note, for `latest` no longer has those you leave out, and read it back with `keep latest`. Old citations stay good.

## Cite and read back what is kept

    keep latest mail 'messages#<id>' --refs     # the line of one row (OBJECT#ID); without --refs, the row
    keep latest notes visa/fees/ --refs         # the lines of a file or a folder
    keep latest 'keep:notes/visa/fees/page.html sha256:4a67fd1506934744'   # exactly those bytes
    keep latest notes visa/fees/ --to /some/empty/folder                   # writes .../visa/fees/page.html
    keep latest notes visa/fees/ --json                                    # who, when, from where

A picture or a PDF needs `> FILE` (not `2>&1`) or `--to`. To search a whole source:
`keep latest notes --to EMPTY-FOLDER`, then `rg` there.

## Before you call a report finished

    keep check --refs-in report.md              # does every citation in it hold?
    keep check --refs-in reports/               # all in a folder; not in hidden folders, which it names; or reports/*.md

Exit 0: every line that has a hash holds; a name without one is only pointed out ("without a hash, on line 4"), so read the notes too. Exit 1 with "no citation in it" means there was nothing to check (`"references":0` with `--json`). It says so when a newer version came in since, or when what is
cited was printed by a command that failed; neither fails the check. With `--json` they are counted
(`older`) and named line by line. It cannot tell whether the original supports what you wrote; read that yourself.

## When an original turns out wrong, or new

    keep check --citing 'keep:notes/a.html sha256:4a67fd1506934744' --refs-in reports/ .work/   # file, line and text of each place

Without the hash: every version. It also shows the lines that use its footnote (`[k1]`, `[k1-k3]`; after an empty line, indent a citation under its label), its mail number alone, or its address alone. Exit 1 means not found in the files that were read,
which is no proof that nothing cites it; it names the hidden folders that it passed over and counts what is not plain text (PDF), so see to those too. What repeats the thing
in other words, or a number worked out from it, is not found: run the `grep` it prints, and add the words and numbers. Messages, mails and calendars are not in any folder.

## What changed

    keep diff notes visa/fees/page.html         # the newest version against the one before it
    keep diff 'keep:notes/a.html sha256:4a67fd1506934744' 'keep:notes/a.html sha256:b9206f47fe7c8d5d'
    keep ls notes --arrivals                    # when something came, how much, and by whom if they said so with --by; no names

## Exit codes

0 fine; 1 refused and nothing stored, or a problem found, or `diff` found a difference; 2 not
understood; 3 stored, but look at it: marked, or the command of `add` failed; 4 could not be
done or looked up at all: no such source, file or folder, only one version, seen once, for `diff`, or a
disk that is not attached. "Holds nothing" above is such a 4.

`check` may say `not read: N files` (a disk away, only in the cloud) or `not here whole yet` (not synced).
That is neither good nor lost; `check --full` reads (and downloads). A citation that needs one exits 4.
