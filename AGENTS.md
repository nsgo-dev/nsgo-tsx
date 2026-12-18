# NSGo TSX

NSGo TSX runs apps written in TSX on NSGo, a cross-platform native UI engine in Go, as a module of its own beside it. Read [ARCHITECTURE.md](ARCHITECTURE.md) before coding, then the relevant subjects.

## Principles

- Build on NSGo's public API alone, at the version `go.mod` pins. What TSX needs that NSGo lacks is NSGo's change to make, in its repository; never copy its internals or reach around its API.
- Treat NSH (`longbridge/nsh`) as a reference, not a constraint: keep its behavior and names by default, depart where a design is clearer or easier to maintain, and record why in [engines and NSH](docs/architecture/engines.md). No test reads NSH's checkout or holds TSX to what NSH does.
- Assume only macOS, Xcode and Go on a user's machine: building and testing every target from there needs nothing else, Node included.
- Never hand-write C, and use cgo only where Go itself demands it.
- Write configuration files people edit by hand in YAML, never JSON.
- Mark unimplemented designs as goals; never document them as existing behavior.
- Break public APIs whenever that makes them cleaner and simpler, as NSGo does, and record each break in a `Breaking:` changelog bullet with how to update.

## Working with the user

- Commit or push only when the user asks.
- An explicit request to publish a named version covers the release commit, tag and pushes; requests to prepare a release, edit documents or record release rules do not.
- When an agent creates or comments on an issue or pull request, end it with the agent's model, such as `🤖 Claude Opus 5.5`.
- Bring a branch up to date with `main` by rebasing onto it, never by merging; push with `--force-with-lease`.
- Move the NSGo pin, to a release or a pseudo-version of its `main`, only with the changes it needs here, in one pull request.

## Verification

Run `go tool nsgo check` and `go tool nsgo test` from the repository root, never `go vet` or `go test` directly. The root covers the module's packages; an example's TSX is type-checked and its `*.test.tsx` run only from its own directory, where its `nsgo.yaml` enables the plugin. Name the targets a change touches in one `go tool nsgo check -target a,b -jobs n`; `check.yml` vets every target TSX runs on. Run the web suites with `go tool nsgo test -target web`, one directory a run, on `./internal/js`, `./pkg/tsx` and `./pkg/nsgopkg` when changing the runtime or the page's engine.

## Documentation

- Update a document only when a fact its reader needs changes, and repair documents you touch instead of only appending to them.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep each document within its budget (16 KiB for a README or a subject, 12 KiB for `ARCHITECTURE.md`, 4 KiB for this file); check size after editing and trim when over.
- Keep `docs/public/<lang>/`, the guides for app authors, current with the code; `en/` and `zh/` mirror each other, and the other languages follow them.
- Record user-visible outcomes as one-clause bullets crediting PR authors (`(#12 by @alice)`) in a kebab-case fragment under [`changelog.d/`](changelog.d/README.md) with Keep a Changelog `###` headings, never in `CHANGELOG.md`.
- At release time, rewrite `CHANGELOG.md` from `changelog.d/` for the new version; it keeps only that release, and GitHub Releases hold the history.
- Track planned work and gaps in GitHub Issues, never a roadmap file.
- Keep `README.md` at the root and its translations under `docs/readme/` (`docs/readme/README.zh-CN.md` and any other `docs/readme/README.<lang>.md`) equivalent; everything else, including code comments, is English.
- Keep documentation on the code branch and reconcile it during merges.
