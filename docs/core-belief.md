# Core Beliefs

`keep` is the one door for data that comes in from outside: chats, exports,
statements, system records. It stores what arrived, recognises what it already
has, and says what is missing.

1. Bytes in are bytes out. What arrived is stored as it arrived; anything
   `keep` has to say about it goes beside it, never inside it.

2. The folder is the contract. With `keep` gone, `ls`, `cat` and `shasum` are
   enough to read the data and to prove it is whole. A pointer (`put --pointer`) is not
   something kept: it says which bytes were where on a day, everywhere it shows it is
   called a pointer, and it cannot prove that they are still there.

3. Every arrival is new files, and a kept file is never opened for writing
   again, by anybody. A later version stands next to the earlier one.

4. Quiet is not proof, and a run that succeeded is not proof either. "Nobody
   wrote", "the collector stopped" and "the collector ran but its source had
   gone dumb" look the same on disk. So every run reports how far it looked and
   what it could not read, even when it brings nothing; and every source says
   how long it can be silent, or which days it covers. A hole rings,
   whenever it happened, until that one hole is filled or explained.

5. Declare, do not guess. A source says in one file what it is, where it is
   stored, who fetches it, how often, its longest normal silence, and what makes
   two items the same. `keep` never infers these, and says so when one of them
   has been loosened.

6. When in doubt, keep it and say so. An arrival that looks wrong is stored
   and marked. The only arrivals refused are those that storing would make
   worse: a login beyond doubt, a private file git would hold in plain text, a
   source nobody declared. What is only named like a login is stored, said at once and at
   every `check`: a refusal would cost the original, and nearly all of those are none. `keep` can be wrong about a value, so one
   field can be let through: this is not `--force`, which would turn the door off. It
   takes the name of one field and a written reason, holds for one hand-over, is kept
   on record and is shown at every `check`.

7. All or nothing, and never in silence. An arrival is stored whole or not at
   all; whatever was not taken is reported.

8. Take back without destroying. A wrong arrival is declared void, with a
   reason, in the source's file: readers skip it, the bytes stay, and removing
   the line brings it back.

9. Forget between calls. The program opens, writes, exits; what it knows is on
   disk. It rings no bell itself: `check` fails, and somebody has to be named
   who runs it daily and who gets woken.

`keep` will not become a collector, a parser, a database, a backup or a
scheduler. When a change cannot be squared with one of these, name the conflict
and decide which gives; do not quietly amend the rule.

*Companions: [`anti-patterns.md`](anti-patterns.md) for refusals,
[`invariants.md`](invariants.md) for what a test can check.*
