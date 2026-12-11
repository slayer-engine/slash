#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source bench.go \
	-destination mocks/bench.go -package mocks
