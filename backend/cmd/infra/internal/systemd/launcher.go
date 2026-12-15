package systemd

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/shellquote"
)

// Launcher returns the /usr/local/bin/remote script: it runs the installed
// backend binary with the same BASE_URL, DATA_DIR and INSTALL_DIR as the
// service, overriding whatever the caller's environment holds.
func Launcher(hostname, installDir string) []byte {
	return fmt.Appendf(nil, "#!/bin/bash\nexport BASE_URL=%s\nexport DATA_DIR=%s\nexport INSTALL_DIR=%s\nexec %s \"$@\"\n",
		shellquote.Quote("https://"+hostname),
		shellquote.Quote(installDir+"/data"),
		shellquote.Quote(installDir),
		shellquote.Quote(installDir+"/backend/remote"))
}
