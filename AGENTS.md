# AGENTS.md

Project rules for agents working in this repo.

## Build and test

* **`make check` before any commit.** It runs everything below at once and
  reports each check with its own duration; `./scripts/check.sh --list`
  names them and `./scripts/check.sh vet` runs one. It is also the thing
  that makes a release possible: it stamps the tree it passed on, and
  `make dist` refuses to build unless that stamp matches.
* **The stamp is over file contents, not over HEAD.** `scripts/tree-id.sh`
  hashes every tracked and untracked file by path, mode and contents, so
  committing, amending, rebasing, or merging a branch whose tree is
  already gated leaves the stamp valid. Re-run the gate when the files
  change, not when the history does.
* **Do not run the gate while a delegated review is running its own.**
  Both fan out across every core. Measured on this machine: 197s alone
  against 426s for the same run beside a reviewer's, and `check.sh` has
  the same finding in its own scheduling notes (44s serial against 61s
  all-at-once while four agents built). Wait for the reviewer, or read
  its report first.
* **Bound every unattended run, innermost first: `go test -timeout` <
  the gate's deadline < step `timeout-minutes` < job `timeout-minutes`.**
  Each says something the outer one cannot. A `go test` timeout panics
  and names the test in a goroutine dump. The gate's deadline
  (`CHECK_DEADLINE`, which `gate.yml` sets two minutes inside the step)
  stops `check.sh` with a report: the checks still running, the test
  binaries under them and how long each had run, and the end of each
  check's output. A step timeout names the step, which is the only
  thing that catches a stall in the part of `go test` that is not the
  test: downloading modules, compiling, linking, waiting on the build
  cache lock. It prints nothing else: on the macOS runner a script killed
  at its step bound had no chance to say anything (measured 2026-12-11).
  A job timeout names nothing and cancels the run. Two tests
  in `cmd/localcode` hold the innermost and the outermost bound. Every
  `go test` in the workflows and `check.sh` must carry a `-timeout`.
  Every workflow job must carry a `timeout-minutes`. No test checks the
  step bound. A `build` job with no bound at all ran 44 minutes on a
  75-second step.
* **Size a `-timeout` from the slowest package, not the lane**, because
  `go test` applies it per test binary. `internal/tui` under `-race` is
  most of the race lane and has measured around 500s on the CI macOS
  runner, against Go's silent 600s default. Read the real numbers from a
  recent run before changing one.
* **Download a failed run's log before re-running it.** A re-run replaces
  the attempt's log, and a force-cancelled attempt may keep none at all.
  The 44-minute hang above is still undiagnosed for exactly this reason.
* What it runs, and why each is in it rather than left to memory:
  * `go test ./... -race -parallel 8 -count=1 -timeout 20m` — 3,675 tests
    and 1,663 subtests over 37 packages, two of the tests skipped on macOS.
    The same suite runs a second time without `-race`
    (`go test ./... -count=1 -timeout 20m`), because a test whose timing
    only holds at race-detector speed passes the race lane and fails for
    anybody who runs `go test ./...`. `-count=1` matters: a cached PASS
    is a statement about a previous run of a previous tree. `-parallel 8`
    does not: it bounds only the tests that call `t.Parallel()`, of which
    this repo has ten, all in `internal/config`. The suite's concurrency
    is `go test` running package binaries side by side, which defaults to
    the core count.
    Measured: `-parallel 1` 10s, `-parallel 8` 9s, `-p 1` 61s.
    Inside one package the tests run one after another, so on a machine
    with 8 or more cores both lanes also split their slowest packages
    (`internal/sshterm`, `browser`, `agent`, `daemon`, and `tui` under
    `-race`) into several `go test` processes, by test name: each shard
    but the last takes `-run` with its share, and the last takes `-skip`
    with every name the others took, so a test runs once and a test the
    script misses still runs. `split_race` and `split_plain` in
    `check.sh` list them. On this machine the whole gate went from 215s
    to 144s and 154s. `CHECK_SHARDS=off` runs each lane whole.
    On fewer than 4 cores the checks run one at a time instead
    (`CHECK_SERIAL=on` or `off` overrides). Each check prints a line as
    it ends. With `CHECK_HEARTBEAT` (60 seconds when `CI` is set) the gate
    also reports, that often, the checks still running and the machine's
    load, memory and swap.
  * **The gate workflow's macOS job runs `race plain vet gui` only.**
    Ubuntu runs every check, and the rest give the same answer on either
    machine. `macos-latest` is sometimes an Apple M2 Pro with 5 cores and
    14 GB and sometimes an Apple M1 with 3 cores and 7 GB. Measured on
    2026-12-11 with every check: 7 to 8 minutes on the first, 22 to 29 on
    the second at a load average of 60 to 100, with no memory pressure,
    and one run there failed two tests on load alone. The step bound of
    25 minutes stopped about half the runs.
  * `go vet ./...`, `go build -tags gui ./...`, and
    `go test -tags gui -race ./internal/gui/ -count=1 -timeout 10m`
    (41 tests, CGo). 34 of the 41 are behind the `gui` tag, and only this
    check compiles them. The 7 in `chrome_test.go` and `logo_test.go` are
    untagged on purpose, so the race lane runs them too. The gate runs all
    41 on macOS, one of them skipped: the macOS right-click menu end to
    end, which opens a window and a menu on the screen and which
    `gui-macos-e2e.yml` runs. `gui-windows.yml` runs 37 of the 41 on
    Windows: the 2 in `newwindow_other_test.go` test the macOS and Linux
    link path, and the 2 in `translatemenu_darwin_test.go` and
    `translatemenu_e2e_darwin_test.go` the macOS menu. One more test is
    Windows-only and needs a desktop to click on: the right-click menu end
    to end, which `gui-menu-e2e.yml` runs and every other run skips. Both
    cross-builds run too: `GOOS=windows GOARCH=amd64` and `CGO_ENABLED=0
    GOOS=linux GOARCH=amd64`, each with `go vet ./...` for that system,
    which type-checks the test files a build skips (a `*_windows_test.go`
    among them). Windows and Linux are release targets built from this
    machine, so a break in either is a break in the release.
  * `scripts/check-deadcode.sh` — `go tool deadcode` over `./cmd/localcode`
    built for macOS on any host, diffed against `scripts/deadcode.allow`.
    A Linux build reaches less of `internal/appctl`, so one allowlist
    holds for one target. It fails on a function nothing reaches that is
    not already known, and on an allowlist entry that is no longer
    reported. The "written, tested, never called" shape
    has shipped twice (v0.55.0, v0.57.0); `-test=false` is what makes it
    visible, at the cost of listing the functions only tests call.
  * The Web UI suite (1,475 tests in 120 files; `TestWebUI` runs it too
    under `go test ./...`, and skips itself when node is absent and when
    the gate's own js check runs it), the doc-link
    checker, `gofmt`, and `git diff --check HEAD` — `HEAD` because the bare form
    compares against the index and so inspects nothing once changes are
    staged, which is the state a release is cut from.
* Keep the default build pure Go. The GUI (`internal/gui`) is behind the `gui` build tag and uses CGo; never make a non-tagged package import it.
* **A test that starts a browser takes its profile directory from
  `browsertest.ProfileDir(t)`, not from `t.TempDir()`.** The helper writes
  the profile name first, so nothing is copied from the person's own
  browser, and it removes the directory with a 30 second wait. Call it
  before the manager is made, so the browser's close runs before the
  removal. On Windows `Manager.Close` waits for the browser's own process
  (up to 30 seconds after a kill) and not for its other processes, which
  can still hold a file in the profile. `t.TempDir()` fails the test
  after 2 seconds. Measured over 528 closes on the CI runner, before the
  close waited for a killed browser: 7 ran into the kill, 2 left the
  profile held for 1.2 to 1.3 seconds, and helper processes lived up to
  7.6 seconds. A directory
  still held after the wait fails the test and names the holding
  processes.
* `third_party/vt` is a patched copy of `github.com/charmbracelet/x/vt`,
  used through a `replace` directive in go.mod. Read its `LOCALCODE.md`
  before upgrading or dropping it: the patch is what keeps Korean typed at
  the right margin on the SSH panel's screen.
* Roughly twenty tests in this repo police the repository rather than the
  product: an AST walk over every process-spawn site, the prompt-asset
  inventory in both directions, config drift against the built-in roster,
  the stylesheet's custom properties, the GUI chrome geometry against the
  CSS. They only ever run under `go test`, which is why the gate is
  wired into `make dist` rather than trusted to a habit.

## Parallel agents: isolate them, or do not let them near the tree

An agent fanned out to read this repo runs in the same working directory
as whoever fanned it out. That is one shared, mutable tree. It has already
gone wrong once: a read-only scout wanted to compile-check a probe, left a
`zz_probe_test.go` behind, and ran `git checkout --` on
`internal/provider/bedrock.go` to clean up after itself — while that file
was being edited. Nothing was lost, and only because the agent reported
what it had done.

* **A scout that reads the repo gets `isolation: "worktree"`.** It cannot
  reach the tree being worked in, and it reads a clean `HEAD` — which is
  also the more useful thing for it to report against, since a tree that
  moves under an agent makes every line number it quotes a guess.
* **A reviewer of uncommitted work cannot use a worktree**, because a
  worktree is `HEAD` and the work is not in it yet. Commit first and let
  it review the commit, or hand it the diff. Do not point it at the live
  tree and rely on instructions to keep it read-only.
* **Say which in the prompt either way.** "Do not modify any file, do not
  run git commands that write" costs one line and is the backstop for
  whichever of the two applies.

The cost of a worktree is a few hundred milliseconds and some disk per
agent, and it is auto-removed when unchanged. That is nothing against one
lost edit.

**A worktree isolates the working tree and the index, and nothing else.**
All worktrees share one object store and one set of refs, so a command
that writes those still crosses the boundary: `git branch -D`, `git gc`,
`git reflog expire`, rewriting a ref another worktree is checked out on.
Creating files and `git checkout -- <path>` — the two that caused the
incident above — are safely inside the boundary. Anything that rewrites
history is not, and no agent should be running those here anyway.

## Releasing — docs are mandatory

**Never cut a release without updating the docs.** `make dist` runs
`scripts/release-preflight.sh` and refuses to build if the CHANGELOG is stale or
doc links are broken, but the preflight cannot judge everything. Every release,
follow [RELEASING.md](RELEASING.md) in full. In particular, each release:

* Add a `## vX.Y.Z` entry at the top of `docs/CHANGELOG.md` (fold any `## Unreleased`).
* Re-read the **README.md feature table** against what shipped and update it. This one goes stale the most.
* Flip any now-done item in **docs/IMPROVEMENTS.md** to done with the version.
* Document new commands, flags, config keys, and behavior changes in **docs/USAGE.md**; add new config keys to **config.example.json**.
* Upload every asset the release builds. The in-app update check asks GitHub for the asset list and picks by platform and install shape, so one left out reads as "this release has nothing for your platform".

## Doc style

* English only, except files explicitly maintained as translations.
* BLUF structure: conclusion or required action first, supporting detail later.
* Direct engineering language. No metaphors, promotional phrasing, filler, or implied claims.
* One statement per sentence. Keep the subject and condition explicit.
* Prefer short noun phrases, `*` bullets, and tables for repeated fields or comparisons.
* Use prose only when sequence, rationale, or constraints need explanation.
* No em dashes. Use a period, colon, comma, or parentheses as appropriate.
* Hyphens only inside literal flags, IDs, compound terms, and quoted source text.
* Preserve audit records. Style edits must not change a historical finding, disposition, date, or cited evidence.
