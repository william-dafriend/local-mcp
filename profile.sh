#!/usr/bin/env bash
# profile.sh: benchmark and profile the localmcp Go code.
#
# Standard Go profiling metrics reported:
#   - benchmarks:  ns/op, B/op (bytes allocated per op), allocs/op (alloc count per op)
#   - cpu.prof:    time per function (CPU hotspots)
#   - mem.prof:    alloc_objects / alloc_space (allocation hotspots)
#
# Usage: ./profile.sh [benchtime]    e.g. ./profile.sh 5s   (default 2s)
set -euo pipefail

cd "$(dirname "$0")"

BENCHTIME="${1:-2s}"
OUT=profiles
mkdir -p "$OUT"

echo "==> Benchmarks (ns/op, B/op, allocs/op)"
go test -run='^$' -bench=. -benchmem ./...

for pkg in $(go list ./...); do
	benchmarks=$(go test -list '^Benchmark' "$pkg" 2>/dev/null | grep -v 'no test files' || true)
	if [ -z "$benchmarks" ]; then
		continue
	fi
	name=$(printf '%s' "$pkg" | sed -e 's#^\./##' -e 's#/#_#g')
	echo
	echo "==> Profiling $pkg (benchtime=$BENCHTIME)"
	go test -run='^$' -bench=. -benchmem -benchtime="$BENCHTIME" \
		-cpuprofile="$OUT/$name.cpu.prof" \
		-memprofile="$OUT/$name.mem.prof" \
		"$pkg"
	echo "--- Top allocation counts ($OUT/$name.mem.prof, alloc_objects) ---"
	go tool pprof -top -sample_index=alloc_objects -nodecount=10 "$OUT/$name.mem.prof"
	echo "--- Top allocation bytes ($OUT/$name.mem.prof, alloc_space) ---"
	go tool pprof -top -nodecount=10 "$OUT/$name.mem.prof"
	echo "--- Top CPU consumers ($OUT/$name.cpu.prof) ---"
	go tool pprof -top -nodecount=10 "$OUT/$name.cpu.prof"
done

echo
echo "Profiles written to $OUT/. Interactive inspection:"
echo "  go tool pprof -http=:8080 $OUT/<pkg>.mem.prof   (heap/allocation view)"
echo "  go tool pprof -http=:8080 $OUT/<pkg>.cpu.prof   (CPU view)"
