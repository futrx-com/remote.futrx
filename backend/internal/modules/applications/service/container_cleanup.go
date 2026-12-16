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
