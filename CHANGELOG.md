# Changelog

## 0.1.0 (not installed yet)

First version: `declare`, `put`, `latest`, `ls`, `check`.

- Two kinds of source: `rows` (chats) and `files` (exports, statements, folders).
- One arrival is one folder, moved into place whole; nothing in it is opened for
  writing again. Rows seen again are remembered in `seen/`; `.last` vouches for
  the newest arrival.
- `check` tells three silences apart: nobody looked, a part was not read, and the
  source itself went quiet or a period is not covered.
