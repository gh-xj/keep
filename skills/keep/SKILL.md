---
name: keep
description: Use when a conclusion rests on something from outside (a web page, a statement, a mail, a chat, a call, a scan, a query result) and must still be checkable later; before fetching something again; when a report cites `keep:` lines; or when earlier material has to be found back. `keep` stores originals unchanged, recognises what it has, says what is missing, and gives a line to cite them by.
---

# keep: the original behind a conclusion

A conclusion is worth what it rests on. `keep` holds that, and gives a line that opens it
again. It knows nothing of tasks, trackers or reports; the folder and the line are yours.

Needs `keep --version` 0.3.1 or later.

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
It cannot see that the command before it failed halfway; look at what was stored.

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

## Too large, or temporary

Keep it if you can; a source can be declared on a large disk with `--at`. Only when the
bytes can be made or fetched again, or nobody will need them after a while:

    keep put notes --under scan --refs --pointer "40 GB, made again by run.sh" --until 2027-01-31 disk.img

This keeps no bytes, only the place and the hash (0.4.0 or later). The line opens the file
while it is there; when it is gone, it is gone, and what rests on it no longer holds.

## Cite what is already kept

    keep latest mail 'messages#<id>' --refs     # one row of a source of rows: OBJECT#ID
    keep latest notes visa/fees/ --refs         # a file or a folder

Without `--refs` you get the row or the file itself.

## Reading back

    keep latest 'keep:notes/visa/fees/page.html sha256:4a67fd1506934744'   # exactly those bytes
    keep latest notes visa/fees/ --to /some/empty/folder                   # all of one folder
    keep latest notes visa/fees/ --json                                    # who, when, from where
    keep check --refs-in report.md                                          # does every citation hold?

Run the last one before you call a report finished. Exit 0: every line holds. It says
so when a newer version came in since. It cannot tell whether the original supports
what you wrote; read that yourself.

## Exit codes

0 fine; 1 refused, nothing stored, or a problem found; 2 not understood; 3 stored but
marked; 4 could not be done or looked up at all: no such source, file or folder, or a
disk that is not attached. "Holds nothing" above is such a 4.
