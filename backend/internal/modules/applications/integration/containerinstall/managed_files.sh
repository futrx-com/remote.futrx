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
case "$mode" in adopt|check|publish|prune|retry|uninstall) ;; *) exit 1 ;; esac
safe_dir "${base%/*}"
safe_dir "$receipts"
safe_dir "$root"
if [[ $kind == skills ]]; then
  safe_dir "${root%/*}"
else
  if [[ $mode != uninstall ]] && exists "$base.build" && ! regular "$base.build"; then conflict "$base.build"; fi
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
# Another application may have installed the same name after a manual
# deletion. Its receipt takes precedence over an obsolete claim on uninstall.
claimed_elsewhere() {
  local other
  for other in "${base%/*}"/*."$kind" "${base%/*}"/.remote-*."$kind"; do
    [[ $other != "$receipts" && -d $other && ! -L $other ]] || continue
    if regular "$other/${receipt##*/}"; then return 0; fi
  done
  return 1
}
check_file() {
  if claimed_elsewhere; then conflict "$file"; fi
  if exists "$receipt" && ! regular "$receipt"; then conflict "$receipt"; fi
  if exists "$file" && ! matches; then conflict "$file"; fi
  if [[ $kind == skills ]] && exists "$marker"; then
    regular "$marker" && regular "$receipt" && cmp -s -- "$marker" "$receipt" || conflict "$marker"
  fi
}

# The legacy marker identifies the source build or published skill. Require
# the old release's actual bytes too. Never renew a receipt on a retry.
if [[ $mode == adopt ]]; then
  select_file "$1"
  if exists "$receipt"; then exit 0; fi
  if [[ $kind == skills ]]; then
    if ! exists "$file" && ! exists "$marker"; then exit 0; fi
    regular "$marker" && [[ $(cat -- "$marker") == "$2" ]] || conflict "$marker"
    identity=$2
  else
    if ! exists "$file"; then exit 0; fi
    regular "$base.build" && [[ $(cat -- "$base.build") == "$3" ]] || conflict "$base.build"
    regular "$file" || conflict "$file"
    identity=$(stat -c '%d:%i' -- "$file" && sha256sum -- "$file")
    [[ ${identity#*$'\n'} == "$2  $file" ]] || conflict "$file"
  fi
  if claimed_elsewhere; then conflict "$file"; fi
  if [[ $kind == skills ]] && exists "$file"; then
    regular "$file" || conflict "$file"
    actual=$(sha256sum < "$file")
    [[ ${actual%% *} == "$2" ]] || conflict "$file"
  fi
  mkdir -p -m 755 -- "$receipts"
  tmp=$(mktemp "$receipts/.legacy.XXXXXXXX")
  trap 'rm -f -- "$tmp"' EXIT
  printf '%s' "$identity" > "$tmp"
  ln -T -- "$tmp" "$receipt"
  exit 0
fi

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
# installation succeeds. Explicit uninstall owns the recorded paths even
# after edits. Never recurse into a directory or follow a replacement link.
for name in "$@"; do
  select_file "$name"
  check_file
done
for old in "$receipts"/*; do
  exists "$old" || continue
  select_file "${old##*/}"
  if [[ $mode == uninstall ]]; then
    regular "$receipt" || conflict "$receipt"
    if claimed_elsewhere; then
      rm -f -- "$receipt"
      continue
    fi
  else
    check_file
    if [[ $mode == check || " $* " == *" ${old##*/} "* ]]; then continue; fi
  fi
  rm -f -- "$file"
  if [[ $kind == skills ]]; then
    rm -f -- "$marker"
    if [[ -d ${file%/*} ]]; then rmdir --ignore-fail-on-non-empty -- "${file%/*}"; fi
  fi
  rm -f -- "$receipt"
done
if [[ $mode != check ]]; then
  if [[ -d $receipts ]]; then rmdir --ignore-fail-on-non-empty -- "$receipts"; fi
  if [[ $kind == commands && $# == 0 ]]; then rm -f -- "$base.build"; fi
fi
