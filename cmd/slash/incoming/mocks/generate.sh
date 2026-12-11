#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source git.go \
	-destination mocks/git.go -package mocks
