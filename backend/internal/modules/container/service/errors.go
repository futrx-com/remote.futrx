package service

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// These wrap the project module's errors, so errors.Is still matches them
// after an integration reports one.
var (
	// ErrSetupFailed is a project script failure after container preparation.
	ErrSetupFailed = fmt.Errorf("%w", project.ErrSetupFailed)
	// ErrInsufficientStorage means the host cannot hold another container.
	ErrInsufficientStorage = fmt.Errorf("%w", project.ErrInsufficientStorage)
)
