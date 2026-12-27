#!/bin/sh
# Nanoseconds per operation with this package, golang-lru and ristretto (Go),
# lru and moka (Rust): three runs each, taking turns, the best of each kept.
# Then how often each policy has the answer. Needs Go, Rust and python3.
set -eu
cd "$(dirname "$0")"

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

for f in local shared; do
  binx build "$f.bx" -o "$dir/$f"
  binx build --unchecked "$f.bx" -o "$dir/$f-tuned"
done
binx build ratio.bx -o "$dir/ratio"
(cd go && go build -o "$dir/go" . && go build -o "$dir/go-ratio" ./ratio)
(cd rust && cargo build --release --quiet --target-dir "$dir/target")

for turn in 1 2 3; do
  "$dir/local" >> "$dir/binx.txt"
  "$dir/shared" >> "$dir/binx.txt"
  "$dir/local-tuned" >> "$dir/tuned.txt"
  "$dir/shared-tuned" >> "$dir/tuned.txt"
  "$dir/go" >> "$dir/go.txt"
  "$dir/target/release/cachebench" >> "$dir/rust.txt"
done
uptime

python3 - "$dir" <<'P'
import sys
best = {}
for who in ("binx", "tuned", "go", "rust"):
    for line in open(f"{sys.argv[1]}/{who}.txt"):
        cache, what, ns = line.strip().split("|")
        if who == "tuned":
            cache += " (tuned)"
        best[what, cache] = min(float(ns), best.get((what, cache), 1e9))
for what in dict.fromkeys(w for w, _ in best):
    print(what)
    for (w, cache), ns in sorted(best.items(), key=lambda b: b[1]):
        if w == what:
            print(f"  {cache:24} {ns:8.1f} ns")
P

echo
echo "Hits out of a hundred questions:"
"$dir/ratio"
"$dir/go-ratio"
"$dir/target/release/ratio"
