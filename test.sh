#!/bin/sh
# Runs the package's tests with coverage: ./test.sh [binx test arguments]
#
# Every line must run (100%). `--seed 1` gives a virtual clock: the tests about
# time take no time, and the same lines run each time. tests/data/lru.txt is what
# golang-lru answers to a million questions (tests/data/lru.go).
set -eu
cd "$(dirname "$0")"

binx test --coverage --min 100 --seed 1 "$@"
