---
name: keep
description: Use when a conclusion rests on something from outside (a web page, a statement, a mail, a chat, a call, a scan, a query result) and must still be checkable later; before fetching something again; when a report cites `keep:` lines; or when a work item's material has to be found back. `keep` stores originals unchanged, recognises what it has, says what is missing, and gives a line to cite them by.
---

# keep: the original behind a conclusion

`work` says what is to be done and what came out. `keep` holds what that rests on.
The two meet in two places only: the number of the work item, and the line that cites.

## Before you fetch

    keep ls                       # which sources there are, and up to when
    keep latest work repo/W-0012/ # what this work item has already; "holds nothing" is normal at first

## When you have it, not later

Save the page, the PDF, the JSON answer to a file, then, in the same step:

    keep put work --under repo/W-0012 --refs --note from=https://example.org/page page.html

It answers with one line per file:

    keep:work/repo/W-0012/page.html sha256:4a67fd1506934744

Paste that line where the conclusion stands: in the report, or as evidence of the
work item. Pass on to other agents the conclusion and the line, not a retelling.

- The folder is the repo of the work item and its number. No item: use a short word.
- Give a file a name that says what it is. A second version may have the same name;
  the first line still opens the first version.
- Something nobody can save (a phone call, a screen): write down what you saw or
  heard at once, with the time, and keep that file. Say in the conclusion that it is
  your note and not the original.
- Never hand over a login, a token or a cookie file. `keep` refuses the ones it
  recognises, and it does not recognise all.
- The original stays where it is. `keep` copies; it never moves or deletes.

## Reading back

    keep latest 'keep:work/repo/W-0012/page.html sha256:4a67fd1506934744'   # exactly those bytes
    keep latest work repo/W-0012/ --to /some/empty/folder                   # everything of one item
    keep latest work repo/W-0012/ --json                                    # who, when, from where
    keep check --refs-in report.md                                          # does every citation hold?

Run the last one before you call a report finished. Exit 0: every line holds. It says
so when a newer version came in since. It cannot tell whether the original supports
what you wrote; read that yourself.

## Exit codes

0 fine; 1 refused, nothing stored, or a problem found; 2 not understood; 3 stored but marked; 4 it could not be looked up.
