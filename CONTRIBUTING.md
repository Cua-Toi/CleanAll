# Contributing

Bug reports, translations and new cleaning rules are welcome.

## Set up

Install Go 1.26 and Node 24, plus `windres` (MinGW-w64) on Windows or the Xcode Command Line Tools on macOS. Then run `.\build.ps1` or `./build-mac.sh`. Both run every check before packaging.

The frontend must be built once (`npm ci && npm run build` in `frontend`) before `go test ./...` works from the root, because the app embeds it.

**Never test cleaning on your own files.** `scripts/sandbox.ps1` or `scripts/sandbox-mac.sh` creates a fake profile and prints how to point CleanAll at it.

- Interface with made-up data: `npm run dev` in `frontend`. Add `?case=empty|corrupt|admin|slow|error|failed|behind|noaccess`, `&lang=en`, `&os=mac` or `&disks=1..6` to see each state.
- End-to-end test of the real Windows app: `node e2e.mjs <sandbox folder>` in `frontend`.

## Layout

| Folder | What it does |
|---|---|
| `internal/rules` | What may be cleaned, per system |
| `internal/scan` | Measures; read-only |
| `internal/guard` | Decides whether a path may be deleted |
| `internal/clean` | The only place that deletes the user's files |
| `internal/usage` | Measures a drive for the Disk usage page |
| `internal/schedule` | Task Scheduler and launchd |
| `internal/store` | Settings, history and logs |
| `internal/service` | Connects these to the window and command line |
| `internal/osfs` | Everything specific to Windows or macOS |
| `frontend` | Svelte interface |

## Adding a rule

A rule is safe only if the app rebuilds or downloads the files again by itself and nothing the user made or chose is lost. Anything else is `Review`, which is never selected by default or cleaned by a schedule.

A pull request for a rule needs:

1. A link to documentation, or your own test, showing what the files are and that they come back.
2. The narrowest path that works. No wildcards at the start of a path.
3. The app that must be closed first, if any.
4. A test that proves neighbouring user data survives.
5. Text for "What it is" and "If deleted" that a non-technical person understands.

## Text and translations

Source strings are Vietnamese and serve as keys. The English text is in `internal/i18n/en.json`, shared by Go and the interface. `go test ./internal/i18n` lists anything missing or unused. If you don't write Vietnamese, propose English text and a maintainer will help.

Comments in the code are in Vietnamese. English comments are fine in contributions.
