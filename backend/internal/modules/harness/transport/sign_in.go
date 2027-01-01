package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// signInRoutes serves the providers' sign-in: the catalog every signed-in
// user reads, each provider's raw status, and the code, device, API key, and
// saved-account flows an administrator drives. The bindings configure the
// flows; these routes own only the paths, who may call them, and the
// responses.
type signInRoutes struct {
	accountAccess *accountaccess.Service
	bindings      []auth.Binding
	modules       Modules
	config        Config
}

// signInCatalogResponse is the body of GET /api/agent-auth.
type signInCatalogResponse struct {
	Providers []signInProviderResponse `json:"providers"`
}

// signInProviderResponse is one harness in the sign-in catalog: how it signs
// in and the caller's view of its state.
type signInProviderResponse struct {
	Provider        string                   `json:"provider"`
	Label           string                   `json:"label"`
	Default         bool                     `json:"default,omitempty"`
	ExecutionScopes []module.ExecutionScope  `json:"executionScopes"`
	Authentication  signInPolicyResponse     `json:"authentication"`
	Pairing         *signInPairingResponse   `json:"pairing,omitempty"`
	LimitResetGuide *limitResetGuideResponse `json:"limitResetGuide,omitempty"`
	Status          auth.Snapshot            `json:"status"`
}

// signInPairingResponse names the CLI family and the model vendor of a
// provider that runs one harness's CLI against a third-party vendor's
// models.
type signInPairingResponse struct {
	Family      string `json:"family"`
	FamilyLabel string `json:"familyLabel"`
	Vendor      string `json:"vendor"`
}

// limitResetGuideResponse is what users should know about the usage-limit
// resets on a provider's plan, and where to use them when Remote cannot.
type limitResetGuideResponse struct {
	Note  string `json:"note"`
	URL   string `json:"url,omitempty"`
	Label string `json:"label,omitempty"`
}

// signInPolicyResponse is how a harness signs in, and whether its login
// opens the access gate.
type signInPolicyResponse struct {
	Mode                module.AuthMode       `json:"mode"`
	Instructions        string                `json:"instructions,omitempty"`
	SatisfiesAccessGate bool                  `json:"satisfiesAccessGate"`
	APIKey              *signInAPIKeyResponse `json:"apiKey,omitempty"`
}

// signInAPIKeyResponse tells the user where to create an API key and what
// to call it.
type signInAPIKeyResponse struct {
	CreateURL       string `json:"createUrl"`
	CreateLabel     string `json:"createLabel"`
	CredentialLabel string `json:"credentialLabel"`
}

// newSignInRoutes returns the sign-in routes over bindings, describing the
// harnesses in modules and filtering accounts through accountAccess.
func newSignInRoutes(bindings []auth.Binding, modules Modules, accountAccess *accountaccess.Service, config Config) *signInRoutes {
	return &signInRoutes{
		accountAccess: accountAccess,
		bindings:      append([]auth.Binding(nil), bindings...),
		modules:       modules,
		config:        config,
	}
}

// registerRoutes mounts the catalog and, for each binding, its status route
// and the routes of its flow and saved accounts.
func (s *signInRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-auth", s.handleCatalog)
	for _, binding := range s.bindings {
		prefix := "/api/" + string(binding.ID())
		mux.HandleFunc(prefix+"/auth-status", func(w http.ResponseWriter, r *http.Request) {
			s.handleStatus(binding, w, r)
		})

		switch binding.Flow() {
		case auth.FlowCode:
			mux.HandleFunc(prefix+"/login/start", func(w http.ResponseWriter, r *http.Request) {
				s.handleCodeStart(binding, w, r)
			})
			mux.HandleFunc(prefix+"/login/code", func(w http.ResponseWriter, r *http.Request) {
				s.handleCodeSubmit(binding, w, r)
			})
			mux.HandleFunc(prefix+"/login/plan", func(w http.ResponseWriter, r *http.Request) {
				s.handlePlanSubmit(binding, w, r)
			})
			mux.HandleFunc(prefix+"/login/cancel", func(w http.ResponseWriter, r *http.Request) {
				s.handleCodeCancel(binding, w, r)
			})
		case auth.FlowDevice:
			mux.HandleFunc(prefix+"/login/device", func(w http.ResponseWriter, r *http.Request) {
				s.handleDeviceStart(binding, w, r)
			})
		case auth.FlowAPIKey:
			mux.HandleFunc(prefix+"/login/api-key", func(w http.ResponseWriter, r *http.Request) {
				s.handleAPIKey(binding, w, r)
			})
		}
		if binding.AccountsAvailable() {
			mux.HandleFunc(prefix+"/accounts/import", func(w http.ResponseWriter, r *http.Request) {
				s.handleAccountImport(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts/login", func(w http.ResponseWriter, r *http.Request) {
				s.handleAccountLoginStart(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts/activate", func(w http.ResponseWriter, r *http.Request) {
				s.handleAccountActivate(binding, w, r)
			})
			mux.HandleFunc(prefix+"/accounts", func(w http.ResponseWriter, r *http.Request) {
				s.handleAccountDelete(binding, w, r)
			})
		}
	}
}

// handleCatalog serves GET /api/agent-auth: every configured harness, how it
// signs in, and its state as the caller may see it.
func (s *signInRoutes) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	bindings := make(map[string]auth.Binding, len(s.bindings))
	for _, binding := range s.bindings {
		bindings[string(binding.ID())] = binding
	}
	descriptors := []module.Descriptor(nil)
	if s.modules != nil {
		descriptors = s.modules.Descriptors()
	}
	providers := make([]signInProviderResponse, 0, len(descriptors))
	for _, descriptor := range descriptors {
		status := auth.Snapshot{}
		if descriptor.Auth == module.AuthNone {
			status.Authenticated = true
		} else if binding, ok := bindings[string(descriptor.ID)]; ok {
			status = binding.Snapshot()
			if s.accountAccess != nil {
				var err error
				status, err = s.accountAccess.Visible(r.Context(), binding.ID(), status)
				if err != nil {
					sendAccessError(w, err)
					return
				}
			}
		}
		var apiKey *signInAPIKeyResponse
		if descriptor.APIKeyAuth != nil {
			apiKey = &signInAPIKeyResponse{
				CreateURL:       descriptor.APIKeyAuth.CreateURL,
				CreateLabel:     descriptor.APIKeyAuth.CreateLabel,
				CredentialLabel: descriptor.APIKeyAuth.CredentialLabel,
			}
		}
		var pairing *signInPairingResponse
		if descriptor.Pairing != nil {
			pairing = &signInPairingResponse{
				Family: descriptor.Pairing.Family, FamilyLabel: descriptor.Pairing.FamilyLabel, Vendor: descriptor.Pairing.Vendor,
			}
		}
		var resetGuide *limitResetGuideResponse
		if guide := descriptor.LimitResetGuide; guide != nil {
			resetGuide = &limitResetGuideResponse{Note: guide.Note, URL: guide.URL, Label: guide.Label}
		}
		providers = append(providers, signInProviderResponse{
			Provider:        string(descriptor.ID),
			Pairing:         pairing,
			LimitResetGuide: resetGuide,
			Label:           descriptor.Label,
			Default:         descriptor.Default,
			ExecutionScopes: append([]module.ExecutionScope(nil), descriptor.ExecutionScopes...),
			Authentication: signInPolicyResponse{
				Mode:                descriptor.Auth,
				Instructions:        descriptor.AuthInstructions,
				SatisfiesAccessGate: descriptor.SatisfiesAccessGate,
				APIKey:              apiKey,
			},
			Status: status,
		})
	}
	coretransport.SendJSON(w, http.StatusOK, signInCatalogResponse{Providers: providers})
}

// handleStatus serves the provider's raw status. It is reserved for account
// managers; the catalog gives other users a filtered snapshot.
func (s *signInRoutes) handleStatus(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if s.accountAccess != nil {
		if err := s.accountAccess.RequireManage(r.Context()); err != nil {
			sendAccessError(w, err)
			return
		}
	}
	coretransport.SendJSON(w, http.StatusOK, binding.Status())
}

// handleCodeStart starts the provider's code login, or resumes the running
// one, and answers its authorization URL.
func (s *signInRoutes) handleCodeStart(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
		return
	}
	if binding.AccountsAvailable() {
		coretransport.SendErr(w, http.StatusBadRequest, "account label is required; use the saved-account login flow")
		return
	}

	result, err := binding.StartCode(r.Context())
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

// handleCodeSubmit passes a pasted code to the running login. A 202
// response carries a plan prompt while the same command waits for input.
func (s *signInRoutes) handleCodeSubmit(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
		return
	}

	var body struct {
		Code string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := binding.SubmitCode(r.Context(), body.Code); err != nil {
		sendCodeLoginError(w, binding, err)
		return
	}
	if login := binding.Snapshot().Login; login.PlanPrompt != nil {
		coretransport.SendJSON(w, http.StatusAccepted, map[string]any{"success": false, "login": login})
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handlePlanSubmit finishes a pending code login with the selected plan.
func (s *signInRoutes) handlePlanSubmit(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
		return
	}
	var plan auth.LoginPlanSelection
	if err := readJSONBody(r, &plan); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := binding.SubmitPlan(r.Context(), plan); err != nil {
		sendCodeLoginError(w, binding, err)
		return
	}
	s.sendSnapshot(w, r, binding)
}

// sendCodeLoginError distinguishes invalid input from a failed login.
func sendCodeLoginError(w http.ResponseWriter, binding auth.Binding, err error) {
	status := http.StatusInternalServerError
	if binding.IsCodeInputError(err) {
		status = http.StatusBadRequest
	}
	coretransport.SendErr(w, status, err.Error())
}

// handleCodeCancel stops the running code login, if any.
func (s *signInRoutes) handleCodeCancel(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
		return
	}
	if err := binding.CancelCode(r.Context()); err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleDeviceStart starts the provider's device login, or returns the one
// still active, and answers its state.
func (s *signInRoutes) handleDeviceStart(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
		return
	}
	if binding.AccountsAvailable() {
		coretransport.SendErr(w, http.StatusBadRequest, "account label is required; use the saved-account login flow")
		return
	}
	state, err := binding.StartDevice(r.Context())
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, state)
}

// handleAPIKey saves (POST) or removes (DELETE) the provider's API key, or one
// of its API key accounts, and answers the snapshot, never the key.
func (s *signInRoutes) handleAPIKey(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.config.requireAdmin(w, r) {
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
		if auth.IsPermissionDenied(err) {
			status = http.StatusForbidden
		} else if errors.Is(err, auth.ErrDuplicateLogin) || errors.Is(err, auth.ErrAccountInUse) {
			status = http.StatusConflict
		} else if errors.Is(err, auth.ErrAccountIdentityMismatch) || errors.Is(err, auth.ErrInvalidImport) || errors.Is(err, auth.ErrAPIKeyRequired) || errors.Is(err, auth.ErrAPIKeyRejected) ||
			errors.Is(err, auth.ErrAccountLabelRequired) || errors.Is(err, auth.ErrAccountLabelInvalid) ||
			errors.Is(err, auth.ErrAccountLabelConflict) || errors.Is(err, auth.ErrAccountNotFound) {
			status = http.StatusBadRequest
		}
		coretransport.SendErr(w, status, err.Error())
		return
	}
	s.sendSnapshot(w, r, binding)
}

// handleAccountImport saves the provider's current host login as a new saved
// account.
func (s *signInRoutes) handleAccountImport(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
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
		sendAccountError(w, err)
		return
	}
	s.sendSnapshot(w, r, binding)
}

// handleAccountLoginStart starts a login for a new saved account, or to
// reconnect one, and answers the login's state.
func (s *signInRoutes) handleAccountLoginStart(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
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
		sendAccountError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, state)
}

// handleAccountActivate makes a saved account the provider's active account.
func (s *signInRoutes) handleAccountActivate(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAccess(w, r) {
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
		sendAccountError(w, err)
		return
	}
	s.sendSnapshot(w, r, binding)
}

// handleAccountDelete removes a saved account (DELETE).
func (s *signInRoutes) handleAccountDelete(binding auth.Binding, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.config.requireAdmin(w, r) {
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
		sendAccountError(w, err)
		return
	}
	s.sendSnapshot(w, r, binding)
}

// sendSnapshot gives the chat registry the same filtered selection on a
// management response as on the catalog and status socket.
func (s *signInRoutes) sendSnapshot(w http.ResponseWriter, r *http.Request, binding auth.Binding) {
	snapshot := binding.Snapshot()
	if s.accountAccess != nil {
		var err error
		snapshot, err = s.accountAccess.Visible(r.Context(), binding.ID(), snapshot)
		if err != nil {
			sendAccessError(w, err)
			return
		}
	}
	coretransport.SendJSON(w, http.StatusOK, snapshot)
}

// requireMutationAccess lets only an administrator's POST through.
func (s *signInRoutes) requireMutationAccess(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	return s.config.requireAdmin(w, r)
}

// sendAccountError answers a failed saved-account operation: 403 for a
// refusal, 400 for a bad label, 404 for an unknown account, 409 for an
// account that cannot change now, and 500 otherwise.
func sendAccountError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case auth.IsPermissionDenied(err):
		status = http.StatusForbidden
	case errors.Is(err, auth.ErrAccountLabelRequired), errors.Is(err, auth.ErrAccountLabelInvalid), errors.Is(err, auth.ErrAccountLabelConflict):
		status = http.StatusBadRequest
	case errors.Is(err, auth.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, auth.ErrDuplicateLogin), errors.Is(err, auth.ErrAccountInUse), errors.Is(err, auth.ErrActiveAccountDelete),
		errors.Is(err, auth.ErrAccountLoginInProgress), errors.Is(err, auth.ErrAccountIdentityMismatch):
		status = http.StatusConflict
	}
	coretransport.SendErr(w, status, err.Error())
}
