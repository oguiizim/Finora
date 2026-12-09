#!/bin/bash
set -e

go run ./cmd/migrate "$@"
