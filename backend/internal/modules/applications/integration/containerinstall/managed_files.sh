# Run inside the target container. Only names from the new release and
# this app's receipt directories participate, even across skipped releases.
set -euo pipefail
mode=$1
base=$2
kind=$3
root=$4
shift 4
receipts=$base.$kind
conflict() {
  printf 'Managed file conflict at %s. Move the local file aside and retry.\n' "$1" >&2
  exit 1
}
regular() { [[ -f "$1" && ! -L "$1" ]]; }
exists() { [[ -e "$1" || -L "$1" ]]; }
safe_dir() {
  if exists "$1" && [[ -L "$1" || ! -d "$1" ]]; then conflict "$1"; fi
}
safe_dir "${base%/*}"
safe_dir "$receipts"
safe_dir "$root"
if [[ $kind == skills ]]; then
  safe_dir "${root%/*}"
else
  if exists "$base.build" && ! regular "$base.build"; then conflict "$base.build"; fi
fi

# Never use paths read from receipts. Commands have device, inode and SHA-256
# receipts. Skills have a per-app hash and the workspace publication marker.
select_file() {
  [[ $1 =~ ^[a-z0-9][a-z0-9-]*$ ]] || conflict "$receipts"
  receipt=$receipts/$1
  file=$root/$1
  if [[ $kind == skills ]]; then
    safe_dir "$file"
    marker=$file/.skill.sha256
    file=$file/SKILL.md
  fi
}
matches() {
  regular "$receipt" && regular "$file" || return 1
  if [[ $kind == skills ]]; then
    regular "$marker" || return 1
    local hash
    hash=$(sha256sum < "$file") || return 1
    [[ ${hash%% *} == "$(cat -- "$receipt")" && ${hash%% *} == "$(cat -- "$marker")" ]]
  else
    local identity
    identity=$(stat -c '%d:%i' -- "$file" && sha256sum -- "$file") || return 1
    [[ $identity == "$(cat -- "$receipt")" ]]
  fi
}
check_file() {
  if exists "$receipt" && ! regular "$receipt"; then conflict "$receipt"; fi
  if exists "$file" && ! matches; then conflict "$file"; fi
  if [[ $kind == skills ]] && exists "$marker"; then
    regular "$marker" && regular "$receipt" && cmp -s -- "$marker" "$receipt" || conflict "$marker"
  fi
}

if [[ $mode == publish ]]; then
  select_file "$1"
  check_file
  if regular "$file" && [[ $(cat -- "$receipt") == "$2" ]]; then cat >/dev/null; exit 0; fi
  mkdir -p -m 755 -- "${file%/*}" "$receipts"
  tmp=$(mktemp "${file%/*}/.skill.XXXXXXXX")
  trap 'rm -f -- "$tmp"' EXIT
  cat > "$tmp"
  actual=$(sha256sum < "$tmp")
  [[ ${actual%% *} == "$2" ]]
  chmod 644 "$tmp"
  check_file
  mv -fT -- "$tmp" "$file"
  for dest in "$receipt" "$marker"; do
    tmp=$(mktemp "${dest%/*}/.hash.XXXXXXXX")
    printf '%s' "$2" > "$tmp"
    chmod 644 "$tmp"
    mv -fT -- "$tmp" "$dest"
  done
  exit 0
fi

# Check the full set before provisioning. Prune only after the new
# installation succeeds. Uninstall preserves edits and releases ownership.
for name in "$@"; do
  select_file "$name"
  check_file
done
for old in "$receipts"/*; do
  exists "$old" || continue
  select_file "${old##*/}"
  if [[ $mode != uninstall ]]; then
    check_file
    if [[ $mode == check || " $* " == *" ${old##*/} "* ]]; then continue; fi
  fi
  if matches; then rm -f -- "$file"; fi
  if [[ $kind == skills ]]; then
    if regular "$marker" && regular "$receipt" && cmp -s -- "$marker" "$receipt"; then
      rm -f -- "$marker"
    fi
    if [[ -d ${file%/*} ]]; then rmdir --ignore-fail-on-non-empty -- "${file%/*}"; fi
  fi
  rm -f -- "$receipt"
done
if [[ $mode != check ]]; then
  if [[ -d $receipts ]]; then rmdir --ignore-fail-on-non-empty -- "$receipts"; fi
  if [[ $kind == commands && $# == 0 ]]; then rm -f -- "$base.build"; fi
fi
