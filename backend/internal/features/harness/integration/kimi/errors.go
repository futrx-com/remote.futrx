package kimi

import "errors"

var errHeadlessPlanMode = errors.New("Kimi Plan mode requires an interactive terminal. Select Default for Remote chat or use Kimi in the workspace terminal")

var ErrKimiNotFound = errors.New("kimi CLI not found on PATH - install it first")
