package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// planUsageReader reads the plan limits of the host login and of every saved
// account. Saved accounts are read as the system, because quota sampling has
// no user; what callers see of the readings is filtered by permission.
type planUsageReader struct {
	// accounts is nil when saved accounts are unavailable.
	accounts              *auth.AccountService
	paths                 *hostPaths
	credentialSyncTimeout time.Duration
}

var _ service.PlanUsageReader = (*Provider)(nil)

// readCodexRateLimits starts an app server on home, or on the host login when
// home is empty, and returns the Codex windows its rate-limit read reports.
func readCodexRateLimits(ctx context.Context, paths *hostPaths, home string) ([]service.Quota, error) {
	ctx, cancel := context.WithTimeout(ctx, service.PlanUsageAccountReadTimeout)
	defer cancel()

	cmd := exec.Command("codex", "app-server")
	if home == "" {
		cmd.Env = paths.authEnv(paths.host.Variables())
	} else {
		cmd.Env = isolatedCodexAuthEnvFor(paths.host.Variables(), home)
	}
	var result json.RawMessage
	_, err := harnessruntime.Converse(ctx, cmd, planUsageExitGrace, func(stdin io.Writer, stdout io.Reader) error {
		var err error
		result, err = requestCodexRateLimits(stdin, stdout)
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Codex usage read timed out: %w", ctx.Err())
		}
		return nil, err
	}
	return codexharness.RateLimitQuotas(result, time.Now().UnixMilli()), nil
}

// requestCodexRateLimits initializes the app server and returns the raw
// result of one account/rateLimits/read.
func requestCodexRateLimits(stdin io.Writer, stdout io.Reader) (json.RawMessage, error) {
	encoder := json.NewEncoder(stdin)
	if err := encoder.Encode(map[string]any{
		"method": "initialize", "id": 1,
		"params": map[string]any{
			"clientInfo":   map[string]string{"name": "remote-futrx", "title": "Remote", "version": "1"},
			"capabilities": map[string]bool{"experimentalApi": true},
		},
	}); err != nil {
		return nil, err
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
				return nil, fmt.Errorf("initialize: %s", response.Error.Message)
			}
			if err := encoder.Encode(map[string]any{"method": "initialized", "params": map[string]any{}}); err != nil {
				return nil, err
			}
			// Like a background poll, skip the separate reset-credit lookup.
			if err := encoder.Encode(map[string]any{
				"method": "account/rateLimits/read", "id": 2,
				"params": map[string]bool{"excludeResetCreditDetails": true},
			}); err != nil {
				return nil, err
			}
		case 2:
			if response.Error != nil {
				return nil, fmt.Errorf("Codex could not report usage: %s", response.Error.Message)
			}
			return response.Result, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("Codex app-server closed before reporting usage")
}

// read reads the plan limits of the host login and of every saved account,
// as ReadPlanUsage describes.
func (r planUsageReader) read(ctx context.Context) []service.AccountPlanUsage {
	var usages []service.AccountPlanUsage
	readHost, hostAccountID := true, ""
	if r.accounts != nil {
		snapshot := r.accounts.AccountsSnapshot()
		if _, snap := r.paths.snapCredentialPath(); snap {
			hostAccountID = snapshot.ActiveAccountID
		} else {
			for _, account := range snapshot.Items {
				r.accounts.WithIdleIsolatedAccount(account.ID, func() {
					usages = append(usages, r.readSavedAccountUsage(ctx, account.ID))
				})
			}
			readHost = snapshot.ActiveAccountID == ""
		}
	}
	if readHost {
		readHostLogin := func() {
			signedIn, _, usesAPIKey := r.paths.authenticated()
			if !signedIn || usesAPIKey {
				return
			}
			windows, err := readCodexRateLimits(ctx, r.paths, "")
			usages = append(usages, service.AccountPlanUsage{AccountID: hostAccountID, Windows: windows, Err: err})
		}
		if r.accounts == nil {
			readHostLogin()
		} else {
			r.accounts.WithIdleHostLogin(hostAccountID, readHostLogin)
		}
	}
	return usages
}

// readSavedAccountUsage reads one saved account's rate limits in a private
// CODEX_HOME, then offers a login the app server refreshed to the account's
// vault record by the same rules as a run.
func (r planUsageReader) readSavedAccountUsage(ctx context.Context, accountID string) service.AccountPlanUsage {
	usage := service.AccountPlanUsage{AccountID: accountID}
	saved, _, err := r.accounts.CredentialForRun(rbac.ContextWithSystemActor(ctx), accountID)
	if err != nil {
		usage.Err = err
		return usage
	}
	root, home, err := prepareIsolatedCodexHome("remote-codex-usage-*")
	if err != nil {
		usage.Err = fmt.Errorf("prepare Codex usage read: %w", err)
		return usage
	}
	defer os.RemoveAll(root)
	credentialPath := filepath.Join(home, "auth.json")
	if err := os.WriteFile(credentialPath, saved.Credential, corestorage.FileMode); err != nil {
		usage.Err = err
		return usage
	}

	usage.Windows, usage.Err = readCodexRateLimits(ctx, r.paths, home)
	if usage.Err == nil && len(usage.Windows) == 0 {
		usage.Err = errors.New("Codex did not report plan limits for this account")
	}

	if refreshed, err := os.ReadFile(credentialPath); err == nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), r.credentialSyncTimeout)
		if err := r.accounts.CaptureRunCredential(captureCtx, saved, refreshed); err != nil {
			log.Printf("codex plan usage: keep refreshed login for account %s: %v", accountID, err)
		}
		cancel()
	}
	return usage
}
