package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// AgentAuthHandler exposes the shared host-side auth flows registered by the
// agent module catalog. Provider packages configure those flows; HTTP owns only
// route, access-control, and response policy.
type AgentAuthHandler struct {
	accountAccess *harnessaccountaccess.Service
	bindings      []harnessauth.Binding
	modules       agentModuleDescriptors
	auth          *authservice.Service
	audit         serviceaudit.Recorder
}

type agentModuleDescriptors interface {
	Descriptors() []harnessmodule.Descriptor
}

func NewAgentAuthHandler(
	bindings []harnessauth.Binding,
	auth *authservice.Service,
	modules ...agentModuleDescriptors,
) *AgentAuthHandler {
	handler := &AgentAuthHandler{
		bindings: append([]harnessauth.Binding(nil), bindings...),
		auth:     auth,
	}
	if len(modules) > 0 {
		handler.modules = modules[0]
	}
	return handler
}

func (h *AgentAuthHandler) WithAccountAccess(access *harnessaccountaccess.Service) *AgentAuthHandler {
	h.accountAccess = access
	return h
}

// WithAudit records host-wide provider credential changes. These tokens are
// shared by every project on the box, so who connected one matters.
func (h *AgentAuthHandler) WithAudit(recorder serviceaudit.Recorder) *AgentAuthHandler {
	h.audit = recorder
	return h
}

// recordAgentAuth writes one provider-credential line. There is no true
// "disconnect" flow today, so cancelling an in-flight login is the closest
// thing and is recorded as one.
func (h *AgentAuthHandler) recordAgentAuth(
	r *http.Request,
	binding harnessauth.Binding,
	action, step string,
	err error,
) {
	recordAudit(
		h.audit, r, action,
		serviceaudit.Target{Type: serviceaudit.TargetAgent, ID: string(binding.ID()), Name: string(binding.ID())},
		serviceaudit.Meta{"step": step},
		err,
	)
}

func (h *AgentAuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-auth", h.handleCatalog)
	for _, binding := range h.bindings {
		binding := binding
		prefix := "/api/" + string(binding.ID())
		mux.HandleFunc(prefix+"/auth-status", func(w http.ResponseWriter, r *http.Request) {
			h.handleStatus(binding, w, r)
		})

		switch binding.Flow() {
		case harnessauth.FlowCode:
			mux.HandleFunc(prefix+"/login/start", func(w http.ResponseWriter, r *http.Request) {
				h.handleCodeStart(binding, w, r)
			})
			mux.HandleFunc(prefix+"/login/code", func(w http.ResponseWriter, r *http.Request) {
				h.handleCodeSubmit(binding, w, r)
			})
			mux.HandleFunc(prefix+"/login/cancel", func(w http.ResponseWriter, r *http.Request) {
				h.handleCodeCancel(binding, w, r)
			})
		case harnessauth.FlowDevice:
			mux.HandleFunc(prefix+"/login/device", func(w http.ResponseWriter, r *http.Request) {
				h.handleDeviceStart(binding, w, r)
			})
		case harnessauth.FlowAPIKey:
			mux.HandleFunc(prefix+"/login/api-key", func(w http.ResponseWriter, r *http.Request) {
				h.handleAPIKey(binding, w, r)
			})
		}
		if binding.AccountsAvailable() {
			mux.HandleFunc(prefix+"/accounts/import", func(w http.ResponseWriter, r *http.Request) {
				h.handleAccountImport(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts/login", func(w http.ResponseWriter, r *http.Request) {
				h.handleAccountLoginStart(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts/activate", func(w http.ResponseWriter, r *http.Request) {
				h.handleAccountActivate(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts", func(w http.ResponseWriter, r *http.Request) {
				h.handleAccountDelete(binding, w, r)
			})
		}
	}
}

type agentAuthCatalogResponse struct {
	Providers []agentAuthProviderResponse `json:"providers"`
}

type agentAuthProviderResponse struct {
	Provider        string                         `json:"provider"`
	Label           string                         `json:"label"`
	Default         bool                           `json:"default,omitempty"`
	ExecutionScopes []harnessmodule.ExecutionScope `json:"executionScopes"`
	Authentication  agentAuthPolicyResponse        `json:"authentication"`
	Pairing         *agentAuthPairingResponse      `json:"pairing,omitempty"`
	Status          harnessauth.Snapshot           `json:"status"`
}

// agentAuthPairingResponse names the CLI family and the model vendor of a
// provider that runs one harness's CLI against a third-party vendor's
// models.
type agentAuthPairingResponse struct {
	Family      string `json:"family"`
	FamilyLabel string `json:"familyLabel"`
	Vendor      string `json:"vendor"`
}

type agentAuthPolicyResponse struct {
	Mode                harnessmodule.AuthMode   `json:"mode"`
	Instructions        string                   `json:"instructions,omitempty"`
	SatisfiesAccessGate bool                     `json:"satisfiesAccessGate"`
	APIKey              *agentAuthAPIKeyResponse `json:"apiKey,omitempty"`
}

type agentAuthAPIKeyResponse struct {
	CreateURL       string `json:"createUrl"`
	CreateLabel     string `json:"createLabel"`
	CredentialLabel string `json:"credentialLabel"`
}

func (h *AgentAuthHandler) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	bindings := make(map[string]harnessauth.Binding, len(h.bindings))
	for _, binding := range h.bindings {
		bindings[string(binding.ID())] = binding
	}
	descriptors := []harnessmodule.Descriptor(nil)
	if h.modules != nil {
		descriptors = h.modules.Descriptors()
	}
	providers := make([]agentAuthProviderResponse, 0, len(descriptors))
	for _, descriptor := range descriptors {
		status := harnessauth.Snapshot{}
		if descriptor.Auth == harnessmodule.AuthNone {
			status.Authenticated = true
		} else if binding, ok := bindings[string(descriptor.ID)]; ok {
			status = binding.Snapshot()
			if h.accountAccess != nil {
				var err error
				status, err = h.accountAccess.Visible(r.Context(), binding.ID(), status)
				if err != nil {
					accesshandler.SendError(w, err)
					return
				}
			}
		}
		var apiKey *agentAuthAPIKeyResponse
		if descriptor.APIKeyAuth != nil {
			apiKey = &agentAuthAPIKeyResponse{
				CreateURL:       descriptor.APIKeyAuth.CreateURL,
				CreateLabel:     descriptor.APIKeyAuth.CreateLabel,
				CredentialLabel: descriptor.APIKeyAuth.CredentialLabel,
			}
		}
		var pairing *agentAuthPairingResponse
		if descriptor.Pairing != nil {
			pairing = &agentAuthPairingResponse{
				Family: descriptor.Pairing.Family, FamilyLabel: descriptor.Pairing.FamilyLabel, Vendor: descriptor.Pairing.Vendor,
			}
		}
		providers = append(providers, agentAuthProviderResponse{
			Provider:        string(descriptor.ID),
			Pairing:         pairing,
			Label:           descriptor.Label,
			Default:         descriptor.Default,
			ExecutionScopes: append([]harnessmodule.ExecutionScope(nil), descriptor.ExecutionScopes...),
			Authentication: agentAuthPolicyResponse{
				Mode:                descriptor.Auth,
				Instructions:        descriptor.AuthInstructions,
				SatisfiesAccessGate: descriptor.SatisfiesAccessGate,
				APIKey:              apiKey,
			},
			Status: status,
		})
	}
	coretransport.SendJSON(w, http.StatusOK, agentAuthCatalogResponse{Providers: providers})
}

// Raw status is reserved for account managers; the catalog exposes filtered
// snapshots to other registered users.
func (h *AgentAuthHandler) handleStatus(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if h.accountAccess != nil {
		if err := h.accountAccess.RequireManage(r.Context()); err != nil {
			accesshandler.SendError(w, err)
			return
		}
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Status())
}

func (h *AgentAuthHandler) handleCodeStart(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	if binding.AccountsAvailable() {
		coretransport.SendErr(w, http.StatusBadRequest, "account label is required; use the saved-account login flow")
		return
	}

	result, err := binding.StartCode(r.Context())
	h.recordAgentAuth(r, binding, serviceaudit.ActionSettingsAgentConnect, "start", err)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{"url": result.URL}
	if result.Resumed {
		out["resumed"] = true
	}
	coretransport.SendJSON(w, http.StatusOK, out)
}

func (h *AgentAuthHandler) handleCodeSubmit(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}

	var body struct {
		Code string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	err := binding.SubmitCode(r.Context(), body.Code)
	h.recordAgentAuth(r, binding, serviceaudit.ActionSettingsAgentConnect, "code", err)
	if err != nil {
		status := http.StatusInternalServerError
		if binding.IsCodeInputError(err) {
			status = http.StatusBadRequest
		}
		coretransport.SendErr(w, status, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *AgentAuthHandler) handleCodeCancel(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	err := binding.CancelCode(r.Context())
	h.recordAgentAuth(r, binding, serviceaudit.ActionSettingsAgentDisconnect, "cancel", err)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AgentAuthHandler) handleDeviceStart(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	if binding.AccountsAvailable() {
		coretransport.SendErr(w, http.StatusBadRequest, "account label is required; use the saved-account login flow")
		return
	}
	state, err := binding.StartDevice(r.Context())
	h.recordAgentAuth(r, binding, serviceaudit.ActionSettingsAgentConnect, "device", err)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, state)
}

func (h *AgentAuthHandler) handleAPIKey(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.requireAdminAccess(w, r) {
		return
	}

	var err error
	if r.Method == http.MethodDelete {
		err = binding.DeleteAPIKey(r.Context())
	} else {
		var body struct {
			APIKey    string `json:"apiKey"`
			Label     string `json:"label"`
			AccountID string `json:"accountId"`
		}
		if decodeErr := readJSONBody(r, &body); decodeErr != nil {
			coretransport.SendErr(w, http.StatusBadRequest, decodeErr.Error())
			return
		}
		err = binding.SetAPIKeyAccount(r.Context(), body.Label, body.AccountID, body.APIKey)
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, rbac.ErrDenied) || errors.Is(err, rbac.ErrActorRequired) {
			status = http.StatusForbidden
		} else if errors.Is(err, harnessauth.ErrAPIKeyRequired) || errors.Is(err, harnessauth.ErrAPIKeyRejected) ||
			errors.Is(err, harnessauth.ErrAccountLabelRequired) || errors.Is(err, harnessauth.ErrAccountLabelInvalid) ||
			errors.Is(err, harnessauth.ErrAccountLabelConflict) || errors.Is(err, harnessauth.ErrAccountNotFound) {
			status = http.StatusBadRequest
		}
		coretransport.SendErr(w, status, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Snapshot())
}

func (h *AgentAuthHandler) handleAccountImport(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := binding.ImportCurrentAccount(r.Context(), body.Label); err != nil {
		h.sendAccountError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Snapshot())
}

func (h *AgentAuthHandler) handleAccountLoginStart(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	var body struct {
		Label     string `json:"label"`
		AccountID string `json:"accountId"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	state, err := binding.StartAccountLogin(r.Context(), body.Label, body.AccountID)
	if err != nil {
		h.sendAccountError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, state)
}

func (h *AgentAuthHandler) handleAccountActivate(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if !h.requireMutationAccess(w, r) {
		return
	}
	var body struct {
		AccountID string `json:"accountId"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := binding.ActivateAccount(r.Context(), body.AccountID); err != nil {
		h.sendAccountError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Snapshot())
}

func (h *AgentAuthHandler) handleAccountDelete(binding harnessauth.Binding, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.requireAdminAccess(w, r) {
		return
	}
	var body struct {
		AccountID string `json:"accountId"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := binding.DeleteAccount(r.Context(), body.AccountID); err != nil {
		h.sendAccountError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Snapshot())
}

func (h *AgentAuthHandler) sendAccountError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, rbac.ErrDenied), errors.Is(err, rbac.ErrActorRequired):
		status = http.StatusForbidden
	case errors.Is(err, harnessauth.ErrAccountLabelRequired), errors.Is(err, harnessauth.ErrAccountLabelInvalid), errors.Is(err, harnessauth.ErrAccountLabelConflict):
		status = http.StatusBadRequest
	case errors.Is(err, harnessauth.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, harnessauth.ErrAccountInUse), errors.Is(err, harnessauth.ErrActiveAccountDelete),
		errors.Is(err, harnessauth.ErrAccountLoginInProgress), errors.Is(err, harnessauth.ErrAccountIdentityMismatch):
		status = http.StatusConflict
	}
	coretransport.SendErr(w, status, err.Error())
}

func (h *AgentAuthHandler) requireMutationAccess(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	return h.requireAdminAccess(w, r)
}

func (h *AgentAuthHandler) requireAdminAccess(w http.ResponseWriter, r *http.Request) bool {
	if h.auth == nil {
		return true
	}
	email, err := callerEmailFromRequest(r, h.auth)
	if err != nil || email == "" {
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	if ok, _ := h.auth.IsAdmin(r.Context(), email); !ok {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return false
	}
	return true
}

func readJSONBody(r *http.Request, v any) error {
	const max = 1 << 16
	body := http.MaxBytesReader(nil, r.Body, max)
	defer body.Close()
	if err := json.NewDecoder(body).Decode(v); err != nil {
		return fmt.Errorf("invalid json: %w", err)
	}
	return nil
}
