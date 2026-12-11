package claude

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// queryEffortOptions asks Claude Code's local /effort command for the
// choices available to the account and configuration. Unlike --help, it
// lists session settings such as Ultracode only when workflows are on. The
// command runs locally and spends no tokens.
func queryEffortOptions(ctx context.Context, machine adapter.Machine) ([]service.CapabilityOption, error) {
	output, err := machine.Output(ctx, "-p", "--no-session-persistence", "--output-format", "json", "/effort")
	if err != nil {
		return nil, err
	}
	var response modelCommandResponse
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, err
	}
	if response.IsError {
		return nil, errors.New(strings.TrimSpace(response.Result))
	}
	options := parseEffortCommandOptions(response.Result)
	if len(options) == 0 {
		return nil, errors.New("claude effort command did not list available choices")
	}
	return options, nil
}
