package lifecycle

import "errors"

var ErrContainerBusy = errors.New("container has an active agent process")
