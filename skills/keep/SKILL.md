---
name: keep
description: Use when a conclusion rests on something from outside (a web page, a statement, a mail, a chat, a call, a scan, a query result) and must still be checkable later; before fetching something again; when a report cites `keep:` lines; or when earlier material has to be found back. `keep` stores originals unchanged, recognises what it has, says what is missing, and gives a line to cite them by.
---

# keep: the original behind a conclusion

A conclusion is worth what it rests on. `keep` holds that, and gives a line that opens it
again. It knows nothing of tasks, trackers or reports; the folder and the line are yours.

Needs `keep --version` 0.5.1 or later. The examples use a source called `notes`; `keep ls` shows yours.

## Before you fetch

    keep latest notes visa/fees/ # what this piece of research has already; "holds nothing" is normal at first

Name the source if you know it. If not, `keep ls` lists them and up to when each goes
(`--json` for scripts). It mostly takes a second, and up to a minute when much came in
since the last check.

## When you have it, not later

Save the page, the PDF, the JSON answer to a file, then, in the same step:

    keep put notes --under visa/fees --refs --note from=https://example.org/page page.html

Several pages at once, each with its own address: `--list LIST` in place of `--note` and
the files; on each line a path, a tab, and the address (`printf '%s\t%s\n' a.html https://...`).

Text that is in no file yet: `... | keep put notes --under visa/fees --refs --name page.txt -`.

Not sure what it will do? The same line with `--dry-run` says so, also what the file would be called, and stores nothing.

It answers with one line per file:

    keep:notes/visa/fees/page.html sha256:4a67fd1506934744

If somebody kept the same file before, the line has the name they gave it; use it as it is.

Paste that line where the conclusion stands: in the report, or in the task's
record. Pass on to other agents the conclusion and the line, not a retelling.

- The folder is yours to choose: whatever others will look under, always the same way.
- Give a file a name that says what it is. A second version may have the same name;
  the first line still opens the first version.
- Something nobody can save (a phone call, a screen): write down what you saw or
  heard at once, with the time, and keep that file. Say in the conclusion that it is
  your note and not the original.
- Never hand over a login, a token or a cookie file. `keep` refuses the ones it
  recognises, and it does not recognise all.
- The original stays where it is. `keep` copies; it never moves or deletes.

## What a command printed

    keep run notes --under visa/fees --name hits.json --refs -- sqlite3 -json fees.db 'select * from fee'

It stores the output as `hits.json`, what went to standard error, if anything, as `hits.json.stderr`, and with
them the command line and how it ended. A pipe into `keep put` cannot see an exit
code that is not 0, or that nothing came but an error; this can. It cannot see a wrong question or an empty
result: the answer says how many lines came and shows the start of standard error, so read the result once.

- What printed nothing gets no line to cite.
- There is no shell: for a pipe write `-- bash -o pipefail -c 'a | b'`. Without `pipefail` a failure
  of `a` is not seen; with it, `... | head` counts as failed when `head` stops first, so leave it out there.
- Exit 3: **the command failed, and its output is stored all the same**. The answer says with
  which exit code and how to read it. Cite it only to show that it failed; for a result, mend it and run it again.
- The command cannot ask you anything (no terminal). It is stopped after 10 minutes; `--timeout 1h` gives it longer.
- A command line with a login in it is refused before it runs: it would be written down.

## When it refuses something that is no login

Look at the value first. If it is a login, take it out and hand over the rest. If it is none
(a page number called `token`), name the field and say why, without the value itself:

    keep put notes --under visa/fees --refs --not-a-login 'token=the number of a page' page.json

That holds for this one call, is written down, and every `keep check` shows it.

## Too large, or temporary

Keep it if you can; a source can be declared on a large disk with `--at`. Only when the
bytes can be made or fetched again, or nobody will need them after a while:

    keep put notes --under scan --refs --pointer "40 GB, made again by run.sh" --until 2027-01-31 disk.img

This keeps no bytes, only the place and the hash. The line opens the file while it is there;
when it is gone, it is gone, and what rests on it no longer holds.

## Cite what is already kept

    keep latest mail 'messages#<id>' --refs     # one row of a source of rows: OBJECT#ID
    keep latest notes visa/fees/ --refs         # a file or a folder

Without `--refs` you get the row or the file itself.

## Reading back

    keep latest 'keep:notes/visa/fees/page.html sha256:4a67fd1506934744'   # exactly those bytes
    keep latest notes visa/fees/ --to /some/empty/folder                   # all of one folder, or one file; writes .../visa/fees/page.html
    keep latest notes visa/fees/ --json                                    # who, when, from where

## Before you call a report finished

    keep check --refs-in report.md              # does every citation in it hold?
    keep check --refs-in reports/               # all in a folder, but for those that cite nothing (it says how many); or reports/*.md

Exit 0: every line that has a hash holds; a name without one is only pointed out ("without a hash, on line 4"). It says so when a newer version came in since, or when what is
cited was printed by a command that failed; neither fails the check. With `--json` they are counted
(`older`) and named line by line. It cannot tell whether the original supports what you wrote; read that yourself.

## What changed

    keep diff notes visa/fees/page.html         # the newest version against the one before it
    keep diff 'keep:notes/a.html sha256:4a67fd1506934744' 'keep:notes/a.html sha256:b9206f47fe7c8d5d'
    keep ls notes --arrivals                    # when something came, how much, and by whom if they said so with --by; no names

## Exit codes

0 fine; 1 refused and nothing stored, or a problem found, or `diff` found a difference; 2 not
understood; 3 stored, but look at it: marked, or the command of `run` failed; 4 could not be
done or looked up at all: no such source, file or folder, only one version, seen once, for `diff`, or a
disk that is not attached. "Holds nothing" above is such a 4.
