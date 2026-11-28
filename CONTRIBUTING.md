# Contributing

## Setup

Requires Go (version in `go.mod`), Node (version in `web/.nvmrc`) and `make`.

Settings come from the environment. Both binaries also read `.env` in the working directory, and shell variables take priority. The `make run-*`, `dev-web` and `api-docs` targets create `.env` from `.env.example` when it is missing.

```bash
cp .env.example .env
make web build   # build the GUI and both binaries
make test lint   # run before opening a PR
```

For GUI work, run `make run-client` and `make dev-web` in separate terminals.

## Workflow

- One issue, one pull request, one commit.
- Branch: `feat/<issue>-<slug>`.
- Commit: `type(scope): subject (#issue)`.
