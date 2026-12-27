# Security

Please report a vulnerability through "Report a vulnerability" under the Security tab of
this repository. When GitHub does not offer that, open an issue that says only that you
found something, without what it is. Only the newest release gets fixes.

Worth reporting: stored data that is changed, lost or shown to somebody else; a check that
says ok about damaged data; a login that is printed or written into a record.

Known limits, not vulnerabilities: data is stored in plain text; the search for logins at
the door finds only listed fields; whoever can write to the folder can change the data and
its hashes together. INV-5 and INV-17 in [docs/invariants.md](docs/invariants.md) say so.
