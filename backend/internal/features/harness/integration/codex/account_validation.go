package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// accountReadResponse is the Codex app server's account/read result: the
// signed-in account, if any, and whether OpenAI auth is required.
type accountReadResponse struct {
	Account *struct {
		Type     string `json:"type"`
		Email    string `json:"email"`
		PlanType string `json:"planType"`
	} `json:"account"`
	RequiresOpenAIAuth bool `json:"requiresOpenaiAuth"`
}

// validateAccountCredential checks that credential is a ChatGPT login rather
// than an API key, then has the Codex app server read and refresh it in a
// temporary CODEX_HOME, or in a Snap's own auth.json when codex is a Snap. It
// returns the account's email and plan with the refreshed credential.
func validateAccountCredential(ctx context.Context, credential json.RawMessage, paths *hostPaths) (auth.ValidatedAccount, error) {
	if len(credential) == 0 {
		return auth.ValidatedAccount{}, errors.New("saved Codex credential is empty")
	}
	var raw map[string]any
	if err := json.Unmarshal(credential, &raw); err != nil {
		return auth.ValidatedAccount{}, errors.New("saved Codex credential is not valid JSON")
	}
	mode, usesAPIKey := codexAuthModeFromRaw(raw)
	if usesAPIKey || mode != "chatgpt" {
		return auth.ValidatedAccount{}, errors.New("saved Codex account is not a ChatGPT subscription login")
	}
	if credentialPath, ok := paths.snapCredentialPath(); ok {
		return validateAccountCredentialAtPath(ctx, credential, credentialPath, paths.host.Variables())
	}

	root, home, err := prepareIsolatedCodexHome("remote-codex-validate-*")
	if err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("prepare Codex validation: %w", err)
	}
	defer os.RemoveAll(root)
	credentialPath := filepath.Join(home, "auth.json")
	if err := os.WriteFile(credentialPath, credential, corestorage.FileMode); err != nil {
		return auth.ValidatedAccount{}, err
	}
	return inspectAccountCredential(ctx, home, credentialPath, paths.host.Variables())
}

// validateAccountCredentialAtPath validates credential by staging it at
// credentialPath, for a Codex build that ignores CODEX_HOME, then puts back the
// file that was there before or removes it. A failed restore is returned in
// place of the validation result.
func validateAccountCredentialAtPath(ctx context.Context, credential json.RawMessage, credentialPath string, environ []string) (auth.ValidatedAccount, error) {
	previous, readErr := os.ReadFile(credentialPath)
	hadPrevious := readErr == nil
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return auth.ValidatedAccount{}, fmt.Errorf("read current Codex credential: %w", readErr)
	}
	if err := replaceCredentialFile(credentialPath, credential); err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("stage Codex credential for validation: %w", err)
	}
	validated, validationErr := inspectAccountCredential(ctx, filepath.Dir(credentialPath), credentialPath, environ)
	var restoreErr error
	if hadPrevious {
		restoreErr = replaceCredentialFile(credentialPath, previous)
	} else {
		restoreErr = os.Remove(credentialPath)
		if errors.Is(restoreErr, os.ErrNotExist) {
			restoreErr = nil
		}
	}
	if restoreErr != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("restore current Codex credential after validation: %w", restoreErr)
	}
	return validated, validationErr
}

// inspectAccountCredential runs account/read on the login in home and returns
// its ChatGPT email and plan with the credential Codex left at credentialPath.
// It fails unless Codex reports a ChatGPT account.
func inspectAccountCredential(ctx context.Context, home, credentialPath string, environ []string) (auth.ValidatedAccount, error) {
	account, err := readCodexAccount(ctx, home, environ)
	if err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("validate Codex account: %w", err)
	}
	if account.Account == nil || account.Account.Type != "chatgpt" {
		return auth.ValidatedAccount{}, errors.New("Codex did not recognize a ChatGPT account")
	}
	refreshed, err := os.ReadFile(credentialPath)
	if err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("read refreshed Codex credential: %w", err)
	}
	return auth.ValidatedAccount{
		Email: account.Account.Email, PlanType: account.Account.PlanType,
		Credential: append(json.RawMessage(nil), refreshed...),
	}, nil
}

// codexAuthModeFromRaw returns the lowercased auth_mode of a decoded auth.json
// and whether the login uses an API key: auth_mode "apikey", or no auth_mode
// and an OPENAI_API_KEY field.
func codexAuthModeFromRaw(raw map[string]any) (string, bool) {
	mode, _ := raw["auth_mode"].(string)
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "" {
		_, usesAPIKey := raw["OPENAI_API_KEY"]
		return mode, usesAPIKey
	}
	return mode, mode == "apikey"
}

// readCodexAccount starts `codex app-server` with home as its isolated
// CODEX_HOME and returns its account/read result. The process is killed once
// the read returns.
func readCodexAccount(ctx context.Context, home string, environ []string) (accountReadResponse, error) {
	cmd := exec.CommandContext(ctx, "codex", "app-server")
	cmd.Env = isolatedCodexAuthEnvFor(environ, home)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return accountReadResponse{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return accountReadResponse{}, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return accountReadResponse{}, err
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()
	return readCodexAccountRPC(stdin, stdout)
}

// readCodexAccountRPC performs the app-server JSON-RPC handshake over stdin and
// stdout, then requests account/read with a token refresh and returns the
// decoded result. It blocks until that response, an RPC error, or the end of
// stdout.
func readCodexAccountRPC(stdin io.Writer, stdout io.Reader) (accountReadResponse, error) {
	encoder := json.NewEncoder(stdin)
	if err := encoder.Encode(map[string]any{
		"method": "initialize", "id": 1,
		"params": map[string]any{
			"clientInfo":   map[string]string{"name": "remote-futrx", "title": "Remote", "version": "1"},
			"capabilities": map[string]bool{"experimentalApi": true},
		},
	}); err != nil {
		return accountReadResponse{}, err
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var response rpcResponse
		if err := json.Unmarshal(scanner.Bytes(), &response); err != nil || response.ID == 0 {
			continue
		}
		switch response.ID {
		case 1:
			if response.Error != nil {
				return accountReadResponse{}, fmt.Errorf("initialize: %s", response.Error.Message)
			}
			if err := encoder.Encode(map[string]any{"method": "initialized", "params": map[string]any{}}); err != nil {
				return accountReadResponse{}, err
			}
			if err := encoder.Encode(map[string]any{
				"method": "account/read", "id": 2,
				"params": map[string]bool{"refreshToken": true},
			}); err != nil {
				return accountReadResponse{}, err
			}
		case 2:
			if response.Error != nil {
				return accountReadResponse{}, errors.New(response.Error.Message)
			}
			var account accountReadResponse
			if err := json.Unmarshal(response.Result, &account); err != nil {
				return accountReadResponse{}, fmt.Errorf("decode account/read: %w", err)
			}
			return account, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return accountReadResponse{}, err
	}
	return accountReadResponse{}, errors.New("Codex app-server closed before returning account status")
}
