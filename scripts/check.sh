#!/usr/bin/env bash
# The gate: everything that has to pass before a commit, run at once.
#
# Sequentially this was a two-minute ritual typed from memory, and a ritual
# typed from memory is one somebody skips at the end of a long day. Almost
# none of it is actually ordered — a Windows cross-build has nothing to say
# to the Web UI suite — so it runs concurrently and the whole gate costs
# about what its slowest member costs.
#
# It does NOT run all nine at once, and the reason is worth writing down
# because "make it as parallel as possible" is the obvious wrong answer
# here. Every `go` command already fans out across every core on its own,
# so five of them at once do not share the machine, they oversubscribe it.
# Three schedules, two passes each, on an idle machine (seconds, mean):
#
#                            after an edit   nothing changed
#   all nine at once              14.5             13.0
#   Go serial, rest beside it     15.0             14.5
#   three lanes (this one)        13.0             12.5
#
# The spread is small when nothing else is running. It is not small when
# something else is: the same comparison taken while four agents were
# building in worktrees put all-at-once at 61s against 44s for the serial
# schedule. Lanes win on the quiet machine and degrade gracefully on the
# busy one, which is the combination worth having.
#
# So: lanes, running concurrently, serial within each lane.
#   race   the race suite, because it is the critical path and
#          everything else finishing early is worth nothing if it is slower
#   plain  the same suite without -race (see below)
#   go     the five short Go commands, one after another beside it
#   misc   the checks that are not Go and barely register
#
# The two test lanes also split their slowest packages, each into several
# `go test` processes that run side by side as lanes of their own. That is
# not the oversubscription above. A package does not fan out: its tests
# run one after another (ten tests in the repository call t.Parallel()),
# so internal/sshterm took 172s alone while the rest of the plain lane
# had finished. The split is in split_race and split_plain below. Whole
# gate on this machine (Apple M5: 4 performance and 6 efficiency cores,
# 32 GB, no fan), seconds:
#
#                                         after 90s idle   back to back
#   lanes only                                 215              217
#   split as below                           144, 154         146, 178
#   split finer (5/4/4/3/3, 5/4/2/2)                              153
#   split as below, GOMAXPROCS=4                                  185
#
# Finer is not faster, because the shards then wait for cores rather
# than for their own tests. On fewer than 8 cores the split is off (the
# CI runners have 3 and 4); CHECK_SHARDS=on or off overrides that.
#
# What the summary prints is each check's own duration, which is how the
# next person knows where the time actually goes rather than guessing.
#
# Usage:
#   scripts/check.sh            run everything
#   scripts/check.sh vet test   run only these
#   scripts/check.sh --list     name the checks and exit
# The -timeout on each lane is sized from the slowest PACKAGE, not the
# lane: go test applies it per test binary. internal/tui is 94% of the
# race lane's wall time, and on the CI macOS runner it has measured
# around 500s, which is 80% of Go's silent 10-minute default. The gate
# was one slow runner away from going red on a test that works. 20m
# removes that cliff and still fires well inside the 30-minute job bound.
#
# The plain lane had 10m and hit the same cliff. On two macOS gate runs
# of 2026-11-29 (main at cce35b9 and ba7f3dd, runners whose race lane
# took 905s against 689s to 755s on the others) internal/browser stopped
# at 600.1s both times, and internal/daemon at 600.1s on one and 551.8s
# on the other. Neither commit touched either package. 20m for the plain
# lane too.
#
# What it does not bound is the part of `go test` that is not the test:
# downloading modules, compiling, linking, and waiting on the build cache
# lock. Those need a bound on the step instead, which the workflows set.
set -uo pipefail

cd "$(dirname "$0")/.."

# Each entry is "lane<TAB>name<TAB>command", in the order the summary
# prints them.
#
# -count=1 on the race suite is deliberate. A cached PASS is a statement
# about a previous run of a previous tree, and the one thing a release gate
# must not do is report a result it did not produce.
#
# -parallel 8 is kept for the rule in AGENTS.md and does almost nothing
# here, which is worth knowing before anyone tunes it. It bounds the tests
# that call t.Parallel(), and this repository has ten such calls, all of
# them in internal/config. Measured: -parallel 1 takes 10s and -parallel 8
# takes 9s, while -p 1 takes 61s. All of the concurrency in the suite is
# `go test` running package binaries side by side, which defaults to the
# core count (10 here) and is not set on this line at all. Raising this
# number buys nothing until tests start calling t.Parallel().
#
# HEAD on the whitespace check is equally deliberate. Bare `git diff
# --check` compares the working tree against the index, so it inspects
# nothing at all once the changes are staged — and a release is cut from a
# tree that is committed, which is to say the state where the bare form
# has the least to say. Against HEAD it sees staged and unstaged alike.
# The plain run is not redundant with the race one, and the reason is a
# test that shipped broken. -race is five to ten times slower, so a test
# whose timing assumption only holds at that speed passes the gate and
# fails for anybody who types `go test ./...`. One did: a search cancelled
# two milliseconds in, where the whole tree walked in under two without
# the detector. Its own lane, so it runs beside the slow one rather than
# after it.
# The cross-builds vet too, because a build compiles no test file: a
# *_windows_test.go that does not compile was found only by the Windows
# runner, a quarter of an hour after the push. Vet type-checks the tests
# for that system as well (one to two seconds each, measured).
gotest_race="go test -race -parallel 8 -count=1 -timeout 20m"
gotest_plain="go test -count=1 -timeout 20m"

# The packages each Go test lane splits across processes, as dir:shards
# (see the scheduling notes at the top). In a whole gate before the split
# they took, race lane then plain lane: sshterm 182s and 203s, browser
# 141s and 159s, tui 106s and 23s, daemon 96s and 92s, agent 93s and
# 77s. The next, cmd/localcode, took 55s and 49s.
split_race="internal/sshterm:4 internal/browser:3 internal/tui:3 internal/agent:2 internal/daemon:2"
split_plain="internal/sshterm:4 internal/browser:3 internal/agent:2 internal/daemon:2"

# Split only where there are cores for it. The CI runners have three and
# four, and there more processes would only queue behind each other.
# CHECK_SHARDS=off runs every lane whole; CHECK_SHARDS=on splits anyway.
cores=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 1)
case "${CHECK_SHARDS:-auto}" in
on) ;;
off) split_race="" split_plain="" ;;
*) [ "$cores" -ge 8 ] || { split_race="" split_plain=""; } ;;
esac

# test_names lists the top-level tests, examples and fuzz targets a
# package's test files declare, one per line, sorted. Read from the source
# rather than from `go test -list`, which builds the package first. A name
# from a file this system does not build (a _windows_test.go) matches
# nothing, and the last shard runs whatever this misses (see shard_flags).
test_names() {
	grep -h -o -E '^func (Test|Example|Fuzz)[A-Za-z0-9_]*\(' "$1"/*_test.go 2>/dev/null |
		sed -e 's/^func //' -e 's/($//' | grep -v -x TestMain | sort -u
}

# shard_flags is the go test flag that picks shard k of n of a package's
# tests: every n-th name for shards 1 to n-1, by -run, and for shard n
# everything those did not take, by -skip. So the shards never run a test
# twice, and a test this script cannot see by name still runs, in the
# last one.
shard_flags() {
	local k="$2" n="$3" i=0 re="" name
	while IFS= read -r name; do
		if { [ "$k" -lt "$n" ] && [ $((i % n)) -eq $((k - 1)) ]; } ||
			{ [ "$k" -eq "$n" ] && [ $((i % n)) -ne $((n - 1)) ]; }; then
			re="$re|$name"
		fi
		i=$((i + 1))
	done < <(test_names "$1")
	re="^(${re#|})\$"
	if [ "$k" -lt "$n" ]; then
		printf -- "-run '%s'" "$re"
	else
		printf -- "-skip '%s'" "$re"
	fi
}

module=$(go list -m 2>/dev/null || echo localcode)
checks=()
for lane in race plain; do
	if [ "$lane" = race ]; then
		gt=$gotest_race split=$split_race
	else
		gt=$gotest_plain split=$split_plain
	fi
	if [ -z "$split" ]; then
		checks+=("$lane	$lane	$gt ./...")
		continue
	fi
	# Every package but the split ones. -e so a package that does not
	# load is still named, and fails here rather than going missing.
	except=""
	for s in $split; do except="$except -e $module/${s%%:*}"; done
	checks+=("$lane	$lane	$gt \$(go list -e ./... | grep -v -x -F$except)")
	for s in $split; do
		dir=${s%%:*} n=${s##*:}
		k=1
		while [ "$k" -le "$n" ]; do
			name="$lane.${dir##*/}.$k"
			checks+=("$name	$name	$gt ./$dir $(shard_flags "$dir" "$k" "$n")")
			k=$((k + 1))
		done
	done
done
checks+=(
	"go	vet	go vet ./..."
	"go	gui	go build -tags gui ./... && go test -tags gui -race ./internal/gui/ -count=1 -timeout 10m"
	"go	windows	GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./..."
	"go	linux	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go vet ./..."
	"go	deadcode	scripts/check-deadcode.sh"
	"misc	js	node --experimental-vm-modules --test test/webui/*.test.js"
	"misc	docs	python3 scripts/check-doc-links.py"
	"misc	fmt	scripts/check-fmt.sh"
	"misc	whitespace	git diff --check HEAD"
)

lane_of() { printf '%s' "${1%%	*}"; }
name_of() { local r="${1#*	}"; printf '%s' "${r%%	*}"; }
cmd_of() { local r="${1#*	}"; printf '%s' "${r#*	}"; }

# Each shard is a lane of its own; the rest keep the lanes named above.
lanes=""
for entry in "${checks[@]}"; do
	lane="$(lane_of "$entry")"
	case " $lanes " in *" $lane "*) ;; *) lanes="$lanes $lane" ;; esac
done

if [ "${1:-}" = "--list" ]; then
	for c in "${checks[@]}"; do printf '%s\n' "$(name_of "$c")"; done
	exit 0
fi

# The gui build is CGo and links a native webview, so it can only be built
# for the machine it runs on. Skipped rather than failed off macOS, and it
# says so: a check that quietly vanishes is worse than one that is absent.
skip_gui=""
if [ "$(uname -s)" != "Darwin" ]; then
	skip_gui="not macOS (the gui build is CGo and cannot cross-compile)"
fi

want=("$@")
# A name picks that check, and a lane's name its shards too: "race" is the
# race lane whole, however it is split.
selected() {
	[ ${#want[@]} -eq 0 ] && return 0
	for w in "${want[@]}"; do
		if [ "$w" = "$1" ] || [ "$w" = "${1%%.*}" ]; then return 0; fi
	done
	return 1
}

logdir="$(mktemp -d "${TMPDIR:-/tmp}/localcode-check.XXXXXX")"
trap 'rm -rf "$logdir"' EXIT

run_one() {
	local name="$1" cmd="$2" t0
	if [ "$name" = "gui" ] && [ -n "$skip_gui" ]; then
		printf 'skip\t0\t%s\n' "$skip_gui" > "$logdir/$name.status"
		return
	fi
	t0=$(date +%s)
	if eval "$cmd" > "$logdir/$name.log" 2>&1; then
		printf 'pass\t%s\t\n' "$(($(date +%s) - t0))" > "$logdir/$name.status"
	else
		printf 'fail\t%s\t\n' "$(($(date +%s) - t0))" > "$logdir/$name.status"
	fi
}

names=()
for entry in "${checks[@]}"; do
	name="$(name_of "$entry")"
	selected "$name" && names+=("$name")
done
if [ ${#names[@]} -eq 0 ]; then
	all=""
	for entry in "${checks[@]}"; do all="$all $(name_of "$entry")"; done
	printf 'check: %s names no check. Try one of:%s\n' "${want[*]}" "$all" >&2
	exit 2
fi

# The js check runs the Web UI suite, and TestWebUI in internal/daemon
# would run it twice more, in the race and plain lanes, for nothing: it is
# node either way. Told so, it skips. See internal/daemon/webui_test.go.
if selected js; then
	export LOCALCODE_GATE_RUNS_WEBUI=1
fi

width=0
for name in "${names[@]}"; do [ ${#name} -gt $width ] && width=${#name}; done

started=$(date +%s)
pids=()
for lane in $lanes; do
	(
		for entry in "${checks[@]}"; do
			[ "$(lane_of "$entry")" = "$lane" ] || continue
			name="$(name_of "$entry")"
			selected "$name" || continue
			run_one "$name" "$(cmd_of "$entry")"
		done
	) &
	pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
elapsed=$(($(date +%s) - started))

failed=()
skipped=()
printf '\n'
for name in "${names[@]}"; do
	IFS=$'\t' read -r status secs note < "$logdir/$name.status"
	case "$status" in
	pass) mark="ok  " ;;
	skip) mark="skip"; skipped+=("$name") ;;
	*) mark="FAIL"; failed+=("$name") ;;
	esac
	if [ -n "${note:-}" ]; then
		printf '  %s  %-*s %4ss  %s\n' "$mark" "$width" "$name" "$secs" "$note"
	else
		printf '  %s  %-*s %4ss\n' "$mark" "$width" "$name" "$secs"
	fi
done

if [ ${#failed[@]} -eq 0 ]; then
	printf '\n  all checks passed in %ss\n' "$elapsed"
	# The stamp is what lets the release preflight know this gate ran
	# against THIS tree, without paying for it a second time. See
	# scripts/tree-id.sh and scripts/release-preflight.sh.
	#
	# Only ever written by a full run. "scripts/check.sh vet" passing is
	# not the gate passing, and a stamp that said otherwise would let a
	# release out on one check out of nine.
	#
	# A skip is not a pass either, and this is the same rule. The gui
	# check is CGo against Cocoa and skips off macOS, so a full run on
	# Linux used to leave a stamp saying eleven checks had passed when
	# ten had and one had not been attempted — and the release preflight
	# reads that stamp as permission to build. Releases are cut on the Mac
	# where gui runs, so it never got out, but the stamp claimed more than
	# it knew.
	if [ ${#want[@]} -gt 0 ]; then
		printf '  (a partial run leaves no stamp: the release gate needs all of them)\n'
	elif [ ${#skipped[@]} -gt 0 ]; then
		printf '  (no stamp: %s did not run, and the release gate needs every check)\n' "${skipped[*]}"
	elif ! scripts/tree-id.sh > "$logdir/tree-id"; then
		# The redirect truncates before the script runs, so writing
		# straight to the stamp left a zero-byte file on a failure while
		# this still printed "all checks passed" and exited 0. The next
		# `make dist` then refused with "passed on a different tree",
		# which names the wrong cause and costs a whole rerun.
		rm -f .check-passed
		printf '  (no stamp: the tree identity could not be taken, and the message above says why)\n'
	elif ! mv "$logdir/tree-id" .check-passed; then
		# Unchecked, this had the shape the redirect above just lost: a
		# failed move leaves whatever stamp was there before, which can
		# be one for a different tree, while this still says everything
		# passed.
		rm -f .check-passed
		printf '  (no stamp: it could not be written, and the message above says why)\n'
	fi
	exit 0
fi

for name in "${failed[@]}"; do
	printf '\n===== %s =====\n' "$name"
	cat "$logdir/$name.log"
done
printf '\n  %d of %d checks failed after %ss: %s\n' \
	"${#failed[@]}" "${#names[@]}" "$elapsed" "${failed[*]}"
# A stale stamp would let a release go out on a gate that failed, so it is
# removed rather than left to be believed.
rm -f .check-passed
exit 1
