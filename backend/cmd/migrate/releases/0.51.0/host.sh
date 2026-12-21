#!/bin/sh
# The offline runner holds the migration lock and records completion.
exec go run ./cmd/migrate/releases/0.51.0 --apply
