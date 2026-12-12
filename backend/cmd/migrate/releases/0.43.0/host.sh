#!/bin/sh
set -eu
cd "${DATA_DIR:?}"

for file in applications/projects/*.json; do
    [ -f "$file" ] && [ ! -L "$file" ] || continue
    id=${file##*/}
    id=${id%.json}
    case "$id" in *[!0-9a-f]*) continue ;; esac
    [ "${#id}" -ge 4 ] && [ "${#id}" -le 32 ] || continue

    # A missing project registry cannot establish that every project was deleted.
    if [ ! -d projects ] || [ ! -x projects ]; then
        echo "Cannot check project installation records: projects directory unavailable" >&2
        exit 1
    fi
    project=projects/$id
    [ ! -L "$project" ] || continue
    if [ -e "$project" ]; then
        [ -d "$project" ] && [ -x "$project" ] || continue
        if [ -e "$project/meta.json" ] || [ -L "$project/meta.json" ]; then continue; fi
    fi

    # The application store groups every installed copy for one project in one file.
    owned=$(jq -s --arg id "$id" 'length == 1 and (.[0] |
        type == "object" and all(.[]; type == "object" and .scope == "project" and .projectId == $id))' "$file")
    if [ "$owned" != true ]; then
        echo "Keeping $file: installation records do not establish project ownership" >&2
        continue
    fi
    rm -f -- "$file"
    echo "Removed application installation records for missing project $id"
done
