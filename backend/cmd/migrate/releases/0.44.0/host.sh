#!/bin/sh
# The release runner sets the working directory to the candidate backend.
exec go run ./cmd/migrate/releases/0.44.0
