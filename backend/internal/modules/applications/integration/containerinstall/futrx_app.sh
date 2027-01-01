# Runs inside the project container. Every path comes from Remote's own roots
# and a validated application ID. app.json and the journal are only printed.
set -euo pipefail
mode=$1
id=$2
releases=$3
data_root=$4
units=$5
idle_root=$6
shift 6
[[ $id =~ ^[a-z0-9][a-z0-9-]*$ ]] || { echo "Invalid application ID" >&2; exit 1; }
unit=futrx-app-$id
file=$units/$unit.service
idle=$idle_root/$unit
root=$releases/$id
live=$root/live
held=$root/service
data=$data_root/$id
mark="# Managed by Remote for the application $id"

fail() { printf '%s\n' "$*" >&2; exit 1; }
began=$(date +%s)
journal() { journalctl -u "$unit" -n "${1:-30}" "${@:2}" --no-pager -o short-iso 2>&1 || true; }
# Only what this attempt logged, not the trouble of an earlier one.
why() { journal 30 --since="@$began" >&2; }
owned() {
  [[ -e $file || -L $file ]] || return 0
  [[ -f $file && ! -L $file ]] && grep -Fxq -- "$mark" "$file" || fail "$file belongs to something else. Move it aside and retry."
}
active() { systemctl is-active --quiet "$unit"; }

# The server answers, and with the screens of this release.
serves() {
  local url="http://127.0.0.1:$(cat -- "$1/port")"
  active && curl -fs -o /dev/null --max-time 2 "$url/healthz" &&
    curl -fs --max-time 2 "$url/build.txt" | cmp -s - "$1/frontend/dist/build.txt"
}
ready() {
  local try
  for try in {1..40}; do
    if serves "$1"; then return 0; fi
    sleep 0.25
  done
  echo "$unit did not serve the expected build." >&2
  return 1
}
# Called in conditions, where set -e is off, so every step is checked.
activate() {
  local action=$2
  if ! cmp -s -- "$1/unit.service" "$file"; then
    install -m 644 -- "$1/unit.service" "$file" && systemctl daemon-reload || return 1
    action=restart
  fi
  systemctl enable --quiet "$unit" && systemctl "$action" "$unit" && ready "$1"
}
# Stopping succeeds only when systemd confirms that nothing runs any more.
halt() {
  [[ -e $file ]] || return 0
  systemctl disable --now --quiet "$unit" || true
  local state
  state=$(systemctl show -p ActiveState --value "$unit") || return 1
  [[ $state == inactive || $state == failed ]] || { echo "$unit is still $state." >&2; return 1; }
  if systemctl is-enabled --quiet "$unit" 2>/dev/null; then echo "$unit would start again." >&2; return 1; fi
  systemctl reset-failed "$unit" 2>/dev/null || true
}
forget_unit() {
  rm -f -- "$file" "$idle"
  systemctl daemon-reload
}
# A server that is still starting or stopping can hold its port too, so this
# asks who listens instead of whether the unit is active.
port_is_free() {
  local other listeners pid pids
  for other in "$units"/*-app-"$1".service; do
    [[ -e $other && $other != "$file" ]] || continue
    fail "Port $1 belongs to ${other##*/}."
  done
  listeners=$(ss -Hltnp "sport = :$1")
  [[ -n $listeners ]] || return 0
  pids=$(grep -o 'pid=[0-9]*' <<< "$listeners") || fail "Port $1 is used by something else in this project."
  for pid in $pids; do
    pid=${pid#pid=}
    [[ -e /proc/$pid ]] || continue
    grep -Eq "/$unit\.service(/|\$)" "/proc/$pid/cgroup" || fail "Port $1 is used by something else in this project."
  done
}
# The files Remote wrote for an accompanying service.
forget_service() { # name, config root
  rm -f -- "$units/$1.service" "$idle_root/$1" "$2/$1"/{environment,.environment.sha256,.unit.sha256,.idle.sha256}
  if [[ -d $2/$1 ]]; then rmdir --ignore-fail-on-non-empty -- "$2/$1"; fi
}
write_unit() { # release, port, secrets file or empty, description
  cat > "$1/unit.service" <<UNIT
$mark
[Unit]
Description=$4
After=network.target
StartLimitIntervalSec=0

[Service]
Type=notify
WatchdogSec=150
TimeoutStartSec=120
TimeoutAbortSec=10
TimeoutStopSec=20
WorkingDirectory=$1
${3:+EnvironmentFile=-$3}
ExecStart=/usr/bin/env "APP_ROOT=$1" "APP_DATA=$data" PORT=$2 GOMEMLIMIT=48MiB GOGC=50 "$1/app"
Restart=always
RestartSec=2s
MemoryMax=512M
UMask=0077
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
UNIT
}
# The previous server, screens and settings come back together.
rollback() {
  trap - EXIT
  why
  systemctl stop "$unit" || true
  if [[ -n $previous ]] && activate "$previous" restart; then
    rm -rf -- "$stage"
    exit "$restored"
  fi
  halt || true
  if [[ -z $previous ]]; then forget_unit || true; fi
  rm -rf -- "$stage"
  exit 1
}

case "$mode" in
deploy) # port, build, secrets file or empty, description, exit status after a rollback
  port=$1 build=$2 secrets=$3 description=$4 restored=$5
  owned
  port_is_free "$port"
  mkdir -p -m 755 -- "$releases" "$root" "$idle_root"
  mkdir -p -m 700 -- "$data_root" "$data"
  stage=$(mktemp -d -- "$root/release.XXXXXX")
  trap 'rm -rf -- "$stage"' EXIT
  tar -xzf - --no-same-owner -C "$stage"
  chmod 755 -- "$stage/app"
  printf '%s\n' "$port" > "$stage/port"
  printf '%s\n' "$build" > "$stage/build"
  write_unit "$stage" "$port" "$secrets" "$description"
  printf '%s\n' "$unit" > "$idle"
  previous=
  if [[ -f $live/unit.service ]]; then previous=$(readlink -f -- "$live"); fi
  # Until this link moves, the new server answers readiness checks only.
  ln -s -- "${stage##*/}" "$stage/pending"
  trap rollback EXIT
  activate "$stage" restart
  mv -T -- "$stage/pending" "$live"
  trap - EXIT
  rm -rf -- "$held" "$root"/hold.?????? || echo "Could not remove $held" >&2
  for old in "$root"/release.??????; do
    [[ $old -ef $live ]] || rm -rf -- "$old" || echo "Could not remove old release $old" >&2
  done
  ;;
hold) # installed service or empty, config root. Runs before an update changes the service.
  owned
  # An interrupted update left the original here. Keep it.
  if [[ ! -f $live/unit.service || -d $held ]]; then exit 0; fi
  copy=$(mktemp -d -- "$root/hold.XXXXXX")
  trap 'rm -rf -- "$copy"' EXIT
  if [[ -n $1 && -f $units/$1.service ]]; then
    cp -p -- "$units/$1.service" "$copy/unit"
    if [[ -d $2/$1 ]]; then cp -a -- "$2/$1" "$copy/config"; fi
    if [[ -f $idle_root/$1 ]]; then cp -p -- "$idle_root/$1" "$copy/idle"; fi
  fi
  mv -T -- "$copy" "$held"
  trap - EXIT
  ;;
restore) # build, its service or empty, the failed version's service or empty, config root
  owned
  if [[ ! -f $live/unit.service || $(cat -- "$live/build") != "$1" ]]; then echo missing; exit 0; fi
  # Without this folder the update never reached the services.
  if [[ -d $held ]]; then
    if [[ -n $3 && $3 != "$2" && -e $units/$3.service ]]; then
      systemctl disable --now --quiet "$3"
      forget_service "$3" "$4"
      systemctl daemon-reload
    fi
    if [[ -n $2 && -f $held/unit ]]; then
      cp -p -- "$held/unit" "$units/$2.service"
      if [[ -d $held/config ]]; then
        mkdir -p -m 755 -- "$4/$2"
        cp -a -- "$held/config/." "$4/$2/"
      fi
      if [[ -f $held/idle ]]; then cp -p -- "$held/idle" "$idle_root/$2"; fi
      systemctl daemon-reload
      systemctl enable --quiet "$2"
      systemctl restart "$2"
    fi
  fi
  release=$(readlink -f -- "$live")
  port_is_free "$(cat -- "$release/port")"
  if ! activate "$release" start; then
    why
    halt || true
    exit 1
  fi
  rm -rf -- "$held"
  echo restored
  ;;
start) # build
  owned
  if [[ ! -f $live/unit.service || $(cat -- "$live/build") != "$1" ]]; then echo missing; exit 0; fi
  release=$(readlink -f -- "$live")
  port_is_free "$(cat -- "$release/port")"
  mkdir -p -m 755 -- "$idle_root"
  printf '%s\n' "$unit" > "$idle"
  if ! activate "$release" start; then
    why
    halt || true
    exit 1
  fi
  echo started
  ;;
stop)
  owned
  halt
  ;;
remove) # What the app saved stays in the workspace.
  owned
  halt
  forget_unit
  rm -rf -- "$root"
  ;;
inspect) # build
  if [[ ! -f $live/unit.service || $(cat -- "$live/build") != "$1" ]] || ! cmp -s -- "$live/unit.service" "$file"; then
    echo missing
  elif serves "$live"; then
    echo ready
  else
    echo inactive
  fi
  ;;
ports)
  ss -Hltn | awk '{ sub(/.*:/, "", $4); print $4 }'
  for other in "$units"/*-app-[0-9]*.service; do
    [[ -e $other ]] || continue
    other=${other%.service}
    echo "${other##*-}"
  done
  ;;
logs) # number of lines
  journal "$1"
  ;;
*) exit 1 ;;
esac
