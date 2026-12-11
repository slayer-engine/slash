#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source contract.go \
	-destination mocks/contract.go -package mocks
