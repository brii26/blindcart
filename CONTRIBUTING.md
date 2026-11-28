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

## Server

Set `BLINDCART_SERVER_ADDR` to `0.0.0.0:8080` to listen on all interfaces. The
request log records the route pattern, method, status, duration, validated user
ID, and bytes read and written.
Unmatched URLs are logged without their path or query.

## Workflow

- One issue, one pull request, one commit.
- Branch: `feat/<issue>-<slug>`.
- Commit: `type(scope): subject (#issue)`.
