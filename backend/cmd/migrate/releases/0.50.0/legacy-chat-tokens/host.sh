#!/bin/sh
# The offline runner records completion separately from other release steps.
exec go run ./cmd/migrate/releases/0.50.0/legacy-chat-tokens --apply
