#!/bin/sh
set -eu

suffix=.remote-retire-0.40.0
exists() { [ -e "$1" ] || [ -L "$1" ]; }
regular() { [ ! -L "$1" ] && [ -f "$1" ]; }

valid_digest() {
    case "$1" in *[!0-9a-f]*) return 1 ;; esac
    [ "${#1}" = 64 ]
}

matches_marker() {
    regular "$1" || return 1
    checksum=$(sha256sum < "$1") || exit 1
    [ "${checksum%% *}" = "$expected" ]
}

# GNU mv -nT preserves a concurrently created destination, but also exits 0
# when it skipped the move. Refuse to mark that state complete.
move_exclusively() {
    mv -nT -- "$1" "$2"
    if exists "$1"; then
        echo "migration could not move $1 to $2 without overwriting a file" >&2
        exit 1
    fi
}

retire_group() {
    marker=$1
    shift
    journal=$marker$suffix
    if exists "$journal"; then
        if ! regular "$journal" || exists "$marker"; then
            echo "conflicting migration state at $journal" >&2
            exit 1
        fi
        expected=$(cat -- "$journal")
        if ! valid_digest "$expected"; then
            echo "invalid migration journal at $journal" >&2
            exit 1
        fi
    else
        if ! regular "$marker"; then return 0; fi
        expected=$(cat -- "$marker")
        if ! valid_digest "$expected"; then return 0; fi
        for file in "$@"; do
            if exists "$file$suffix"; then
                echo "reserved migration path already exists: $file$suffix" >&2
                exit 1
            fi
            # Preserve the whole group if it includes an edit or symlink.
            if exists "$file" && ! matches_marker "$file"; then return 0; fi
        done
        # The old release republishes a group only when its marker is stale
        # or absent. Remove the marker from its active location first.
        move_exclusively "$marker" "$journal"
    fi

    # Fixed staging names let a retry resume an interrupted group. Verify the
    # actual staged entries before removing any of them.
    for file in "$@"; do
        if exists "$file"; then move_exclusively "$file" "$file$suffix"; fi
    done
    for file in "$@"; do
        if exists "$file$suffix" && ! matches_marker "$file$suffix"; then
            for original in "$@"; do
                if exists "$original$suffix"; then
                    move_exclusively "$original$suffix" "$original"
                fi
            done
            move_exclusively "$journal" "$marker"
            return 0
        fi
    done
    for file in "$@"; do rm -f -- "$file$suffix"; done
    rm -- "$journal"
}

retire_group "$HOME/.claude/.agents-md.sha256" "$HOME/.claude/CLAUDE.md" "$HOME/.codex/AGENTS.md"
retire_group "$HOME/.minimax/.agents-md.sha256" "$HOME/.minimax/AGENTS.md"
