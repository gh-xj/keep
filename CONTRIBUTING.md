# Contributing

Read [docs/core-belief.md](docs/core-belief.md) and
[docs/anti-patterns.md](docs/anti-patterns.md) first; they are short. Many reasonable
requests are refused there, each with its reason. If you think one of them is wrong,
open an issue that says which, before writing code.

- `task ci` must pass ([Task](https://taskfile.dev)); it takes a minute or two.
  Without Task, run the commands in `Taskfile.yml`.
- What must stay true has a number in [docs/invariants.md](docs/invariants.md) and a test
  that names it. A change of behaviour changes both.
- Old data must stay readable. A new field in `record.json` is optional.
- Tests make up their data. Never put real data into a test or an issue: `keep check`
  prints no file names, but `latest` does.
- A new dependency needs a very good reason. There are two.
