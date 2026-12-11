package minimax

import (
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

var (
	ErrAPIKeyValidationUnavailable = errors.New("MiniMax Token Plan key validation is temporarily unavailable")
	ErrTokenPlanKeyRequired        = fmt.Errorf(
		"MiniMax requires a Token Plan subscription key with the %q prefix; pay-as-you-go API keys are not supported: %w",
		MiniMaxTokenPlanKeyPrefix,
		auth.ErrAPIKeyRejected,
	)
)

var (
	ErrProjectRequired           = errors.New("MiniMax is available in project chats")
	ErrMiniMaxAPIKeyMissing      = errors.New("MiniMax Token Plan subscription key is not configured; add it in Settings → Harnesses")
	ErrMiniMaxRuntimeUnavailable = errors.New("MiniMax runtime model catalog cannot be provisioned")
)

var (
	ErrMiniMaxModelDiscoveryUnavailable = errors.New("MiniMax model discovery is temporarily unavailable")
	ErrMiniMaxModelUnavailable          = errors.New("selected MiniMax model is no longer available")
)
