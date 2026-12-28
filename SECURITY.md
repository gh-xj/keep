# Security

Please report a vulnerability through "Report a vulnerability" under the Security tab of
this repository. When GitHub does not offer that, open an issue that says only that you
found something, without what it is. Only the newest release gets fixes.

Worth reporting: stored data that is changed, lost or shown to somebody else; a check that
says ok about damaged data; a login that is printed or written into a record.

**Since 0.5.7 `keep` does not look for logins in what it stores, unless a source asks for it.** A private key, a cookie or a token that is
handed over is stored like anything else, in plain text, and nothing is said. Run a scanner over the folder of `keep` from time to time, and before you copy it
anywhere: [gitleaks](https://github.com/gitleaks/gitleaks) is one (`gitleaks dir FOLDER`). To have `keep` itself refuse them, write `logins: sure` into the `source.yaml`.

Known limits, not vulnerabilities: data is stored in plain text; with `logins: sure` the search at
the door refuses only what is a login beyond doubt, warns of what is named like one and stores it, and misses others (INV-17). `logins: strict` refuses both. A Google key (`AIza...`) in a web page is stored with a warning, for the page gives it to every visitor; in any other file it is refused behind the name of a login; whoever can write to the folder can change the data and
its hashes together. When `keep run` refuses what a command printed because it seems to hold
a login, the output is not stored, but it stays in a folder for this user only (0700, files 0600)
under the folder for temporary files, never in a source, the current folder or a git repository;
the command line lies beside it in `run.json`; the message gives the command that deletes it, and until then, or until the system clears it, a login
in it lies there in plain text. INV-5 and INV-17 in [docs/invariants.md](docs/invariants.md) say so.

## When a login was stored after all

`keep` never deletes, so this is done by hand, in this order:

1. Change or revoke that login where it is used. That is what makes it harmless: backups and copies may have it already.
2. Find every arrival with it: a scanner names the files, `arrivals/000012/files/...`; with `logins: sure`, `keep ls SOURCE --arrivals` says `may hold a login`. A file or a chat that was handed over again is in more than one.
   Copy what else is in their folders `files` and has no login in it to another place first.
3. For each of them add a line under `void:` in the source's `source.yaml`: `- {arrival: 12, why: held a login}`.
4. Delete the folder `files` in `arrivals/000012` of that source, for each of them, and nothing else.
5. Run `keep check SOURCE`. For files it names every other arrival that was handed one of the same files, also a harmless one, and refers to bytes that are gone now: copy
   what is still in its folder, and do steps 3 and 4 for it too, until `check` names none. For rows it only says how many are missing; the next step ends that.
6. Only then hand over again, without that field, what you copied, the oldest arrival first. Say when it was taken, with `--taken` and the time that `ls --arrivals` shows, or an old version becomes
   the current one; and give the same `--covers` and notes as then.

Until all of this is done `check` rings. A `record.json` stays where it is. It has the names of the fields and no value.
