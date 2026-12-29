# Security

Please report a vulnerability through "Report a vulnerability" under the Security tab of
this repository. When GitHub does not offer that, open an issue that says only that you
found something, without what it is. Only the newest release gets fixes.

Worth reporting: stored data that is changed, lost or shown to somebody else; a check that
says ok about damaged data; a login that is printed or written into a record.

**`keep` does not look for logins in what it stores.** A private key, a cookie or a token that is
handed over is stored like anything else, in plain text, and nothing is said. Run a scanner over the folder of `keep` from time to time, and before you copy it
anywhere: [gitleaks](https://github.com/gitleaks/gitleaks) is one (`gitleaks dir FOLDER`). Only what `keep` writes down itself is looked at first: the command line that `add` runs, `--must-say` and `--note` (INV-17).

Known limits, not vulnerabilities: data is stored in plain text; the look at a command line does not know every form of a login; whoever can write to the folder can change the data and
its hashes together. When what a command printed cannot be stored, it stays in a folder for this user only (0700, files 0600)
under the folder for temporary files, never in a source, the current folder or a git repository, with
the command line beside it in `run.json`; the message gives the command that deletes it. INV-5, INV-17 and INV-30 in [docs/invariants.md](docs/invariants.md) say so.

## When a login was stored after all

`keep` never deletes, so this is done by hand, in this order:

1. Change or revoke that login where it is used. That is what makes it harmless: backups and copies may have it already.
2. Find every arrival with it: a scanner names the files, `arrivals/000012/files/...`. A file or a chat that was handed over again is in more than one.
   In a project with a `large:` line, let the scanner read the folder `at` of that line too: a large file is there, in `AT/arrivals/NUMBER/files/...`, and the project has only a link to it.
   Copy what else is in their folders `files` and has no login in it to another place first.
3. For each of them add a line under `void:` in the source's `source.yaml`, which for a project is its `.keep/config.yaml`: `- {arrival: 12, why: "held a login"}`.
4. Delete the folder `files` in `arrivals/000012` of that source, for each of them, and nothing else. In a project with a `large:` line, delete the folder `files` in
   `AT/arrivals/NUMBER` as well: deleting the link in the project leaves the large file where it is.
5. Run `keep check SOURCE`. For files it names every other arrival that was handed one of the same files, also a harmless one, and refers to bytes that are gone now: copy
   what is still in its folder, and do steps 3 and 4 for it too, until `check` names none. For rows it only says how many are missing; the next step ends that.
6. Only then hand over again, without that field, what you copied, the oldest arrival first. Say when it was taken, with `--taken` and the time that `ls --arrivals` shows, or an old version becomes
   the current one; and give the same `--covers` and notes as then.

Until all of this is done `check` rings, with one exception: a large file that was left below `at` when its arrival is void. Nothing looks at that, and
`keep declare --here` makes no link to it again. A `record.json` stays where it is.
