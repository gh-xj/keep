# Core Beliefs

`keep` is the one door for data that comes in from outside: chats, exports,
statements, system records. It stores what arrived, recognises what it already
has, and says what is missing.

1. Bytes in are bytes out. What arrived is stored as it arrived; anything
   `keep` has to say about it goes beside it, never inside it.

2. The folder is the contract. With `keep` gone, `ls`, `cat` and `shasum` are
   enough to read the data and to prove it is whole.

3. Only add. A later version stands next to the earlier one. Nobody edits a
   kept original, and that includes `keep`.

4. Quiet is not proof. "Nobody wrote", "the collector stopped" and "the
   collector ran but its source was frozen" look the same on disk, so every
   run reports that it looked, what it could not read, and how new the newest
   thing in the source was, even when it brings nothing.

5. Declare, do not guess. A source says in one file what it is, where it is
   stored, who fetches it, how often, how long a silence is normal, and which
   fields name a row. `keep` never infers these.

6. When in doubt, keep it and say so. An arrival that looks wrong is stored
   and marked. The only arrivals refused are those that storing would make
   worse: a login credential, a private file git would hold in plain text, a
   source nobody declared.

7. All or nothing, and never in silence. An arrival is stored whole or not at
   all; a file that was not taken is named.

8. One source, one writer. Everyone else reads.

9. Forget between calls. The program opens, writes, exits; what it knows is on
   disk. It rings no bell itself: `check` fails, and whoever runs it is the bell.

`keep` will not become a collector, a parser, a database, a backup or a
scheduler. When a change cannot be squared with one of these, name the conflict
and decide which gives; do not quietly amend the rule.

*Companions: [`anti-patterns.md`](anti-patterns.md) for refusals,
[`invariants.md`](invariants.md) for what a test can check.*
