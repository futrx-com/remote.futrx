package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// A native context export forks the source session over `kimi acp`. Only a
// fork refused because the source session is missing makes compaction
// unavailable; any other refusal is an ordinary failure.
func TestKimiACPForkDistinguishesMissingGiverFromOtherErrors(t *testing.T) {
	bin := kimiFakeBin(t)
	forkRequest := filepath.Join(bin, "fork-request")
	for _, tc := range []struct {
		response string
		missing  bool
	}{
		{`{"code":-32602,"data":{"session_id":"Session not found"}}`, true},
		{`{"code":-32602,"data":{"model":"Model not found"}}`, false},
		{`{"code":-32000,"message":"authentication required"}`, false},
	} {
		// The fake ACP server advertises session forks, then records the
		// fork request (id 2) and answers it with the error under test.
		kimiWriteScript(t, bin, "kimi", `[ "$1" = acp ] || exit 9
read -r request
echo '{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"fork":{}}}}}'
read -r request
printf '%s\n' "$request" > `+kimiShellQuote(t, forkRequest)+`
echo '{"jsonrpc":"2.0","id":2,"error":`+tc.response+`}'
cat > /dev/null
`)
		provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
		err := provider.Run(context.Background(), service.RunRequest{
			ContextOperation: service.ReadContext,
			Fork:             true,
			ResumeID:         "giver",
			Cwd:              t.TempDir(),
		}, nil)
		if err == nil || errors.Is(err, service.ErrCompactionUnavailable) != tc.missing {
			t.Fatalf("fork response %s: %v", tc.response, err)
		}
		var request struct {
			ID     int
			Method string
			Params struct{ SessionID string }
		}
		if raw, err := os.ReadFile(forkRequest); err != nil || json.Unmarshal(raw, &request) != nil ||
			request.ID != 2 || request.Method != "session/fork" || request.Params.SessionID != "giver" {
			t.Fatalf("fork request = %+v (%v)", request, err)
		}
		if err := os.Remove(forkRequest); err != nil {
			t.Fatal(err)
		}
	}
}
