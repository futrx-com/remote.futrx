#!/bin/sh
# The host runner holds the migration lock and the server is in maintenance mode.
exec go run ./cmd/migrate/releases/0.50.0
