package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// machineCapabilities lists the models and collaboration modes the app
// server on machine reports, with the context windows it leaves out read
// from `codex debug models`. When the app server cannot list them, the
// debug catalog stands in, without modes; when both fail, the fallback
// catalog is returned with a warning and the joined error.
func machineCapabilities(ctx context.Context, machine adapter.Machine) (service.Capabilities, error) {
	models, modes, err := listModels(ctx, machine)
	if err == nil {
		var windowsErr error
		if missingWindows(models) {
			var details modelListResponse
			details, windowsErr = debugModels(ctx, machine)
			fillWindows(&models, details)
		}
		caps := buildCapabilities(models, modes)
		if windowsErr != nil {
			// Without windows a handoff cannot measure what fits this model,
			// so the catalog counts as degraded and is read again sooner.
			caps.Warning = "Codex context windows could not be read from the CLI"
		}
		return caps, nil
	}
	debug, debugErr := debugModels(ctx, machine)
	if debugErr == nil {
		caps := buildCapabilities(debug, collaborationModeListResponse{})
		caps.Warning = "Codex mode discovery is unavailable in this CLI version"
		return caps, nil
	}
	caps := fallbackCapabilities()
	caps.Warning = "Codex capabilities could not be read from the CLI"
	return caps, fmt.Errorf("codex capability discovery: %w", errors.Join(err, debugErr))
}

// listModels asks the app server for every page of model/list and for
// collaborationMode/list. Modes the server cannot list are left empty.
func listModels(ctx context.Context, machine adapter.Machine) (modelListResponse, collaborationModeListResponse, error) {
	exchange := NewExchange(
		Call{Method: "model/list", Params: modelListParams(""), Next: func(result json.RawMessage) any {
			var page modelListResponse
			if json.Unmarshal(result, &page) != nil || page.NextCursor == "" {
				return nil
			}
			return modelListParams(page.NextCursor)
		}},
		Call{Method: "collaborationMode/list", Params: map[string]any{}},
	)
	converseErr := machine.Converse(ctx, exchange, AppServerArgs(nil, service.RunRequest{})...)
	pages, err := exchange.Results("model/list")
	if err != nil {
		return modelListResponse{}, collaborationModeListResponse{}, errors.Join(fmt.Errorf("model/list: %w", err), converseErr)
	}
	var models modelListResponse
	for _, raw := range pages {
		var page modelListResponse
		if err := json.Unmarshal(raw, &page); err != nil {
			return modelListResponse{}, collaborationModeListResponse{}, fmt.Errorf("decode model/list: %w", err)
		}
		models.Data = append(models.Data, page.Data...)
	}
	if len(models.Data) == 0 {
		return modelListResponse{}, collaborationModeListResponse{}, errors.New("model/list returned no models")
	}
	var modes collaborationModeListResponse
	if results, err := exchange.Results("collaborationMode/list"); err == nil && len(results) > 0 {
		_ = json.Unmarshal(results[0], &modes)
	}
	return models, modes, nil
}

// modelListParams returns the params of a model/list page, after cursor.
func modelListParams(cursor string) map[string]any {
	params := map[string]any{"includeHidden": false, "limit": modelListPageSize}
	if cursor != "" {
		params["cursor"] = cursor
	}
	return params
}

// debugModels reads the catalog `codex debug models` prints.
func debugModels(ctx context.Context, machine adapter.Machine) (modelListResponse, error) {
	output, err := machine.Output(ctx, "debug", "models")
	if err != nil {
		return modelListResponse{}, err
	}
	return parseDebugModels(output)
}

// missingWindows reports whether a model lacks its context window or
// the share of it Codex uses.
func missingWindows(models modelListResponse) bool {
	for _, item := range models.Data {
		if item.ContextWindow == 0 || item.EffectiveWindowPct == 0 {
			return true
		}
	}
	return false
}

// fillWindows fills each model's missing context window and effective
// share from details, by model name.
func fillWindows(models *modelListResponse, details modelListResponse) {
	windows := make(map[string]modelListItem, len(details.Data))
	for _, item := range details.Data {
		windows[item.Model] = item
	}
	for i, item := range models.Data {
		info := windows[firstNonEmpty(item.Model, item.ID)]
		if item.ContextWindow == 0 {
			models.Data[i].ContextWindow = info.ContextWindow
		}
		if item.EffectiveWindowPct == 0 {
			models.Data[i].EffectiveWindowPct = info.EffectiveWindowPct
		}
	}
}

// readPlanLimits asks the app server on machine for its login's rate limits
// and saved-up resets. The first answer only counts the resets; the server
// looks their details up separately, so they are asked for only when there
// are any, and the count stands when they cannot be read.
func readPlanLimits(ctx context.Context, machine adapter.Machine) (service.PlanLimits, error) {
	detailed := false
	exchange := NewExchange(Call{
		Method: "account/rateLimits/read", Params: map[string]bool{"excludeResetCreditDetails": true},
		Next: func(result json.RawMessage) any {
			if resets := limitResets(result); detailed || resets == nil || resets.Available == 0 {
				return nil
			}
			detailed = true
			return map[string]bool{"excludeResetCreditDetails": false}
		},
		FirstPageEnough: true,
	})
	converseErr := machine.Converse(ctx, exchange, AppServerArgs(nil, service.RunRequest{})...)
	results, err := exchange.Results("account/rateLimits/read")
	if err != nil {
		if ctx.Err() != nil {
			return service.PlanLimits{}, fmt.Errorf("Codex usage read timed out: %w", ctx.Err())
		}
		if errors.Is(err, ErrExchangeUnanswered) {
			return service.PlanLimits{}, errors.Join(errors.New("Codex app-server closed before reporting usage"), converseErr)
		}
		return service.PlanLimits{}, errors.Join(fmt.Errorf("Codex could not report usage: %w", err), converseErr)
	}
	latest := results[len(results)-1]
	return service.PlanLimits{Windows: RateLimitQuotas(latest, time.Now().UnixMilli()), Resets: limitResets(latest)}, nil
}

// useLimitReset asks the app server on machine to use one reset of its
// login's plan. The attempt ID is the server's idempotency key.
func useLimitReset(ctx context.Context, machine adapter.Machine, request service.LimitResetRequest) (service.LimitResetOutcome, error) {
	params := map[string]string{"idempotencyKey": request.AttemptID}
	if request.ResetID != "" {
		params["creditId"] = request.ResetID
	}
	exchange := NewExchange(Call{Method: "account/rateLimitResetCredit/consume", Params: params})
	converseErr := machine.Converse(ctx, exchange, AppServerArgs(nil, service.RunRequest{})...)
	results, err := exchange.Results("account/rateLimitResetCredit/consume")
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("Codex did not confirm the reset in time: %w", ctx.Err())
		}
		return "", errors.Join(fmt.Errorf("Codex could not use the reset: %w", err), converseErr)
	}
	var answer appServerResetOutcome
	if err := json.Unmarshal(results[0], &answer); err != nil {
		return "", fmt.Errorf("decode the Codex limit reset: %w", err)
	}
	if !answer.Outcome.Valid() {
		return "", fmt.Errorf("%w: %q", ErrUnknownResetOutcome, answer.Outcome)
	}
	return answer.Outcome, nil
}

// describeAccount checks that the login in machine's home is a ChatGPT
// login, and asks the app server, refreshing it, for its account.
func describeAccount(ctx context.Context, machine adapter.Machine) (adapter.AccountProfile, error) {
	content, err := machine.ReadFile(ctx, credentialFile, 0)
	if err != nil {
		return adapter.AccountProfile{}, fmt.Errorf("%w: %w", adapter.ErrNotSignedIn, err)
	}
	var raw map[string]any
	if json.Unmarshal(content, &raw) != nil {
		return adapter.AccountProfile{}, ErrNotALogin
	}
	if mode, apiKey := codexAuthModeFromRaw(raw); apiKey || mode != "chatgpt" {
		return adapter.AccountProfile{}, ErrNotASubscription
	}
	exchange := NewExchange(Call{Method: "account/read", Params: map[string]bool{"refreshToken": true}})
	converseErr := machine.Converse(ctx, exchange, AppServerArgs(nil, service.RunRequest{})...)
	results, err := exchange.Results("account/read")
	if err != nil {
		return adapter.AccountProfile{}, errors.Join(fmt.Errorf("validate Codex account: %w", err), converseErr)
	}
	var account accountReadResponse
	if err := json.Unmarshal(results[0], &account); err != nil {
		return adapter.AccountProfile{}, fmt.Errorf("decode account/read: %w", err)
	}
	if account.Account == nil || account.Account.Type != "chatgpt" {
		return adapter.AccountProfile{}, ErrNoChatGPTAccount
	}
	return adapter.AccountProfile{Email: account.Account.Email, Plan: account.Account.PlanType}, nil
}

// subscriptionLogin returns ErrCodexAPIKeyAuth when the login in machine's
// home is an API key. A missing login passes: the run reports it.
func subscriptionLogin(ctx context.Context, machine adapter.Machine) error {
	content, err := machine.ReadFile(ctx, credentialFile, 0)
	if err != nil {
		return nil
	}
	if err := checkCredential(content); errors.Is(err, ErrCodexAPIKeyAuth) {
		return err
	}
	return nil
}

// checkCredential reads an auth.json: nil for a login, ErrCodexAPIKeyAuth
// for an API key, and ErrNotSignedIn for anything else.
func checkCredential(content []byte) error {
	var raw map[string]any
	if json.Unmarshal(content, &raw) != nil {
		return adapter.ErrNotSignedIn
	}
	mode, apiKey := codexAuthModeFromRaw(raw)
	switch {
	case apiKey:
		return ErrCodexAPIKeyAuth
	case mode == "":
		return adapter.ErrNotSignedIn
	default:
		return nil
	}
}

// readLogin returns the auth.json files hold, or ErrNotSignedIn.
func readLogin(files map[string][]byte) (json.RawMessage, error) {
	content := files[credentialFile]
	if len(strings.TrimSpace(string(content))) == 0 {
		return nil, adapter.ErrNotSignedIn
	}
	if !jsonObject(content) {
		return nil, ErrNotALogin
	}
	return append(json.RawMessage(nil), content...), nil
}

// jsonObject reports whether data is a JSON object.
func jsonObject(data []byte) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(data, &object) == nil && object != nil
}

// classifyFailure recognizes a missing login in what the app server
// printed when it failed before reporting a typed error.
func classifyFailure(failure adapter.Failure) error {
	text := strings.ToLower(failure.Stderr)
	if failure.Event != nil {
		text += "\n" + strings.ToLower(failure.Event.Message)
	}
	// Codex's own words for a missing or expired login.
	for _, marker := range []string{"not logged in", "401 unauthorized", "please run codex login"} {
		if strings.Contains(text, marker) {
			return adapter.ErrNotSignedIn
		}
	}
	return nil
}

// refuseAPIKeyLogin returns ErrCodexAPIKeyAuth when the host login profile
// copies into project containers is an API key, before it is copied.
func refuseAPIKeyLogin(profile provisioning.Profile) error {
	if len(profile.Credentials.Files) == 0 {
		return nil
	}
	content, err := os.ReadFile(profile.Credentials.Files[0].HostPath)
	if err != nil {
		return nil
	}
	if err := checkCredential(content); errors.Is(err, ErrCodexAPIKeyAuth) {
		return err
	}
	return nil
}
