# Verify one existing file in its container before writing its first receipt.
set -euo pipefail
base=$1
kind=$2
root=$3
shift 3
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
# Never claim a name already tracked by a different application.
claimed_elsewhere() {
  local other
  for other in "${base%/*}"/*."$kind" "${base%/*}"/.remote-*."$kind"; do
    [[ $other != "$receipts" && -d $other && ! -L $other ]] || continue
    if regular "$other/${receipt##*/}"; then return 0; fi
  done
  return 1
}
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
