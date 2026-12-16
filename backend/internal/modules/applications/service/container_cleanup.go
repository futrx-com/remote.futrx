package service

import (
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// Record each successful install immediately, including partial installations.
// The inode distinguishes replacements even when two apps ship identical bytes.
// Never execute receipt contents or take a path from inside a receipt.
func writeContainerCommand(out *strings.Builder, id, command, source string) {
	dir := shellQuote(applications.ContainerBuildMarkerDir + "/" + id + ".commands")
	dest := shellQuote("/usr/local/bin/" + command)
	fmt.Fprintf(out, `
  mkdir -p -- %[1]s
  test ! -L %[1]s
  # A preinstall hook may have changed the destination since preflight.
  (
    file=%[3]s
    receipt=%[1]s/%[4]s
    if [[ -L $receipt || ( -e $receipt && ! -f $receipt ) ]]; then
      echo "Managed file conflict at $receipt" >&2
      exit 1
    fi
    if [[ -e $file || -L $file ]]; then
      if [[ ! -f $file || -L $file || ! -f $receipt ]] ||
         [[ "$(stat -c '%%d:%%i' -- "$file" && sha256sum -- "$file")" != "$(cat -- "$receipt")" ]]; then
        echo "Managed file conflict at $file. Move the local file aside and retry." >&2
        exit 1
      fi
    fi
  )
  install -m 0755 -T -- %[2]s %[3]s
  (
    tmp=$(mktemp %[1]s/.receipt.XXXXXXXX)
    trap 'rm -f -- "$tmp"' EXIT
    (stat -c '%%d:%%i' -- %[3]s && sha256sum -- %[3]s) > "$tmp"
    mv -fT -- "$tmp" %[1]s/%[4]s
  )
`, dir, source, dest, shellQuote(command))
}

// Run the custom hook first, in its own shell so exit 0 cannot skip cleanup.
// A failed hook leaves receipts intact for retry. Keep modified commands.
func containerCleanup(app Application, hook []byte) []byte {
	if app.Container == nil {
		return hook
	}
	var out strings.Builder
	out.WriteString("set -euo pipefail\n")
	if len(hook) > 0 {
		out.WriteString("(\n")
		out.Write(hook)
		out.WriteString("\n)\n")
	}
	fmt.Fprintf(&out, "base=%s\n", shellQuote(applications.ContainerBuildMarkerDir+"/"+app.ID))
	out.WriteString(`
if [[ -d "$base.commands" && ! -L "$base.commands" ]]; then
  for receipt in "$base.commands"/*; do
    [[ -f "$receipt" && ! -L "$receipt" ]] || continue
    program=/usr/local/bin/${receipt##*/}
    if [[ -f "$program" && ! -L "$program" ]]; then
      identity="$(stat -c '%d:%i' -- "$program" && sha256sum -- "$program")"
      if [[ "$identity" == "$(cat -- "$receipt")" ]]; then
        rm -f -- "$program"
      fi
    fi
    rm -f -- "$receipt"
  done
  rmdir -- "$base.commands"
fi
rm -f -- "$base.build"
`)
	return []byte(out.String())
}
