#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source check.go \
	-destination mocks/check.go -package mocks
