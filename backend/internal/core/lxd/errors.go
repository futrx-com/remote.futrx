package lxd

import "errors"

// ErrUnavailable reports that the container runtime CLI is not on PATH.
var ErrUnavailable = errors.New("lxc not available")
