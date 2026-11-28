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

## Scenario harness

Run `make scenarios` to build and start separate server and client processes.
The harness uses temporary SQLite storage and a temporary key directory.
It writes JSON results, abbreviated HTTP examples, and `SUMMARY.md` under
`results/scenarios/`. These generated reports are ignored by Git.

Scenarios live in `test/e2e` behind the `e2e` build tag. Name scenario tests
`TestU01...` through `TestU10...` so the command includes them. `TestU00Harness`
checks process startup, restart, health, and persistent database contents.
Use `StartEnv`, the restart helpers, and `Record` for additional scenarios.
`SnapshotDB` returns a hash and an error so a failed snapshot cannot be mistaken
for an unchanged database. The client key directory and server URL are passed
through `BLINDCART_KEYS_DIR` and `BLINDCART_SERVER_URL` for the local service to use.
The current client stub serves only its health endpoint.

`LoadFixture` reads artifacts under `test/fixtures/keys/`. Populate that directory
with the dedicated test artifacts when they become available. Financial and ID
tolerances are defined in `test/e2e/tolerance.go`.
