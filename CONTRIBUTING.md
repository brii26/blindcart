# Contributing

## Setup

Requires Go (version in `go.mod`), Node (version in `web/.nvmrc`) and `make`.

```bash
make web build   # build the GUI and both binaries
make test lint   # run before opening a PR
```

For GUI work, run `make run-client` and `make dev-web` in separate terminals.

## Workflow

- One issue, one pull request, one commit.
- Branch: `feat/<issue>-<slug>`.
- Commit: `type(scope): subject (#issue)`.
