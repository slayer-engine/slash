#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
for source in model manifest command; do
	GOWORK=off go tool mockgen -source "$source.go" \
		-destination "mocks/$source.go" -package mocks
done
GOWORK=off go tool mockgen -destination mocks/reader.go -package mocks \
	io ReadCloser
