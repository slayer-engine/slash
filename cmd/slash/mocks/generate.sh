#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source rash_interfaces.go \
	-destination mocks/rash.go -package mocks
