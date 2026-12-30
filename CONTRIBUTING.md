# Contributing to GoGoPDF

Thank you for considering a contribution. GoGoPDF is a read-only desktop PDF
viewer built with Go, MyGo Native UI and PDFium; see the
[development guide](docs/en/development.md) for setup and the
[design](docs/en/design.md) for component boundaries.

## Getting started

```sh
bash scripts/setup-pdfium.sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
go tool mygo dev
```

On Windows, add `-ldflags="-H=windowsgui"` to the worker `go build` command so
starting it from the app does not open a console window.

## Before you submit a change

Run the checks the project requires:

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool mygo vet .
go tool mygo i18n check
GOGOPDF_REQUIRE_INTEGRATION=1 go test -count=1 ./...
```

- Keep changes scoped to the task and explain constraints in comments.
- Write source comments, documentation, default UI text, errors and commit
  messages in English; see [AGENTS.md](AGENTS.md) for repository conventions.
- Update the matching `docs/zh-CN/` translation in the same change as its
  English source, and the `locales/` catalogs for any user-visible text.
- Commit with English Conventional Commits (`feat:`, `fix:`, `docs:`, ...).
- For UI changes, exercise the application and note the platforms you tested.

## Reporting issues

Open a GitHub issue for bugs and feature requests. For security-sensitive
reports, see [SECURITY.md](SECURITY.md).
