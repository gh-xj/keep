# Security

Please report a vulnerability through "Report a vulnerability" under the Security tab of
this repository. When GitHub does not offer that, open an issue that says only that you
found something, without what it is. Only the newest release gets fixes.

Worth reporting: stored data that is changed, lost or shown to somebody else; a check that
says ok about damaged data; a login that is printed or written into a record.

Known limits, not vulnerabilities: data is stored in plain text; the search for logins at
the door finds only listed fields; whoever can write to the folder can change the data and
its hashes together. When `keep run` refuses what a command printed because it seems to hold
a login, the output is not stored, but it stays in a folder for this user only (0700, files 0600)
under the folder for temporary files, never in a source, the current folder or a git repository;
the message gives the command that deletes it, and until then, or until the system clears it, a login
in it lies there in plain text. INV-5 and INV-17 in [docs/invariants.md](docs/invariants.md) say so.
