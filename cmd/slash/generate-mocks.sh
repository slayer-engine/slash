#!/bin/sh
set -eu
cd "$(dirname "$0")"
GOWORK=off go tool mockgen -destination named_mock_test.go -package main \
	github.com/slayer-engine/slayer/scene/named Listed
GOWORK=off go tool mockgen -source rash_loop_interfaces.go \
	-destination rash_loop_mock_test.go -package main
