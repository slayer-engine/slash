#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
GOWORK=off go tool mockgen -source session.go \
	-destination mocks/session.go -package mocks
GOWORK=off go tool mockgen -destination mocks/writer.go -package mocks \
	io WriteCloser
