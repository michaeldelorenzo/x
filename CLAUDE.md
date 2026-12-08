# CLAUDE.md

Guidance for Claude Code when working in this repository.

## What this is

`github.com/michaeldelorenzo/x` is a small, **public** (MIT) Go module of shared packages that other Go services import. There is no binary and no service here; everything is a library under `pkg/`.

| Package | Purpose |
|---|---|
| `pkg/datastores/pg` | PostgreSQL connection helpers |
| `pkg/errors/validationerrors` | Validation error types |
| `pkg/instrumenting/xapm`, `xlog` | APM and logging wrappers (see `pkg/instrumenting/README.md`) |
| `pkg/phonecountries` | Phone country codes |
| `pkg/servicerunner` | Service lifecycle runner (see its `README.md`) |
| `pkg/testutils` | Test helpers and mock Postgres connections |
| `pkg/types/datetime`, `jsonblob` | Shared value types |
| `pkg/utils/maputils`, `ordered`, `ptr`, `sequence` | Small generic helpers |
| `pkg/zones` | Time zone helpers |

## Commands

```bash
go build ./...
go test ./...          # what CI runs (.github/workflows/tests.yml, Go 1.25)
go vet ./...
gofmt -l .             # must print nothing
go mod tidy            # before committing a dependency change
```

Tests need no database or network.

## Rules

- **This repository is public.** Never add anything from a consuming application: no product or customer names, internal hostnames, issue links to private repositories, credentials, or real personal data in code, tests, comments or commit messages.
- **Every exported symbol is public API.** Consumers pin tagged releases, so renaming, removing or changing the signature or behavior of an exported identifier is a breaking change. Prefer adding over changing; if a break is necessary, mark the commit as breaking (below).
- **Commit messages drive releases.** Merges to `main` run semantic-release with the `conventionalcommits` preset (`.releaserc.json`): `fix:` cuts a patch release, `feat:` a minor, and a `!` after the type or a `BREAKING CHANGE:` footer a major. `chore:`, `docs:`, `test:`, `ci:` and `refactor:` release nothing. Choose the type by its effect on consumers, not by habit.
- **Never edit `CHANGELOG.md` or create tags by hand**; the release workflow writes both (`chore(release): x.y.z`).
- **Keep packages small and dependency-light.** A new third-party dependency lands in every consumer's module graph, so prefer the standard library and justify anything else in the PR.
- **Test what you add.** `testcoverage.yml` records the intended thresholds (90% per package and in total). New code comes with table-driven tests in the same package directory.
- Run `gofmt` and `go mod tidy` before committing. Keep the `go` directive in `go.mod` and the Go version in `.github/workflows/tests.yml` in step.
