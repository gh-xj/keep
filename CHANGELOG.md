# Changelog

## 0.1.2 — 2026-12-26

- A source with `every: none` that is still empty is no problem.

## 0.1.1 — 2026-12-26

- A source with `every: none` takes files without `--covers`.
- `put` says when files that are kept already do not show that a period is there,
  and counts new versions of files too.
- The first-time hint has blanks instead of an example; `declare` names all that
  is missing at once.

## 0.1.0 — 2026-12-26

First version: `declare`, `put`, `latest`, `ls`, `check`.

- Two kinds of source: `rows` (chats) and `files` (exports, statements, folders).
- One arrival is one folder, moved into place whole; nothing in it is opened for
  writing again. Rows seen again are remembered in `seen/`; `.last` vouches for
  the newest arrival.
- `check` tells three silences apart: nobody looked, a part was not read, and the
  source itself went quiet or a period is not covered.
