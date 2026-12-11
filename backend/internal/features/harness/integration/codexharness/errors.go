package codexharness

import (
	"fmt"
	"time"
)

var errAppServerInterruptTimeout = fmt.Errorf(
	"app-server did not complete turn/interrupt within %d seconds",
	CodexHarnessInterruptTimeout/time.Second,
)
