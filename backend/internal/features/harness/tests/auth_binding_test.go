package tests

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// authBindingTestStatus is a provider-specific device status, which bindings
// must pass through unchanged.
type authBindingTestStatus struct {
	Authenticated bool             `json:"authenticated"`
	DeviceLogin   auth.DeviceState `json:"deviceLogin"`
}

func TestAuthDeviceBindingPreservesConcreteStatus(t *testing.T) {
	authenticated := true
	svc := auth.NewDeviceService(auth.DeviceConfig[authBindingTestStatus]{
		Authenticated: func() bool { return authenticated },
		BuildStatus: func() auth.DeviceStatusBuilder[authBindingTestStatus] {
			return func(state auth.DeviceState) authBindingTestStatus {
				return authBindingTestStatus{Authenticated: authenticated, DeviceLogin: state}
			}
		},
	})
	binding := auth.NewDeviceBinding(service.ProviderCodex, svc)

	if binding.ID() != service.ProviderCodex || binding.Flow() != auth.FlowDevice {
		t.Fatalf("binding identity = (%q, %q)", binding.ID(), binding.Flow())
	}
	if !binding.Authenticated() {
		t.Fatal("authenticated service was reported as unauthenticated")
	}
	if _, ok := binding.Status().(authBindingTestStatus); !ok {
		t.Fatalf("status type = %T, want bindingTestStatus", binding.Status())
	}

	subscription, err := binding.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer subscription.Close()

	status, ok := subscription.Next(context.Background())
	if !ok {
		t.Fatal("initial status was not delivered")
	}
	if _, ok := status.(authBindingTestStatus); !ok {
		t.Fatalf("streamed status type = %T, want bindingTestStatus", status)
	}
}

func TestAuthBindingsExposeNormalizedSnapshots(t *testing.T) {
	// The code login is driven to the point where it waits for a pasted code.
	codeService := auth.NewCodeService(auth.CodeConfig{
		Command:        "login",
		Launcher:       authScriptedLauncher{output: "Open https://login.example/code to sign in\n"},
		URLPattern:     regexp.MustCompile(`https://login\.example/code`),
		LoginTimeout:   time.Minute,
		URLReadTimeout: 5 * time.Second,
		ExitTimeout:    5 * time.Second,
		Authenticated:  func() bool { return true },
	})
	code := auth.NewCodeBinding("future-code", codeService)
	if _, err := code.StartCode(context.Background()); err != nil {
		t.Fatalf("StartCode: %v", err)
	}
	t.Cleanup(func() { _ = code.CancelCode(context.Background()) })
	codeSnapshot := code.Snapshot()
	if !codeSnapshot.Authenticated || !codeSnapshot.Login.Active ||
		codeSnapshot.Login.URL != "https://login.example/code" || !codeSnapshot.Login.AwaitingCode {
		t.Fatalf("code snapshot = %#v", codeSnapshot)
	}

	// The device login is driven to the point where it shows its URL and
	// user code.
	stop := make(chan struct{})
	deviceService := auth.NewDeviceService(auth.DeviceConfig[authBindingTestStatus]{
		Command:       "login",
		Launcher:      authScriptedLauncher{output: "Open https://login.example/device\nand enter ABCD-EFGH\n", stop: stop},
		ReadyTimeout:  5 * time.Second,
		LoginTimeout:  time.Minute,
		LoginTTL:      time.Minute,
		URLPattern:    regexp.MustCompile(`https://login\.example/device`),
		CodePattern:   regexp.MustCompile(`[A-Z]{4}-[A-Z]{4}`),
		Authenticated: func() bool { return false },
		BuildStatus: func() auth.DeviceStatusBuilder[authBindingTestStatus] {
			return func(state auth.DeviceState) authBindingTestStatus {
				return authBindingTestStatus{DeviceLogin: state}
			}
		},
		ResolveCompletion: func(error, string) auth.DeviceCompletion { return auth.DeviceCompletion{} },
	})
	device := auth.NewDeviceBinding("future-device", deviceService).WithWarning(func() string {
		return "Use subscription authentication."
	})
	if _, err := device.StartDevice(context.Background()); err != nil {
		t.Fatalf("StartDevice: %v", err)
	}
	t.Cleanup(func() {
		close(stop)
		deadline := time.Now().Add(5 * time.Second)
		for deviceService.LoginState().Active && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
	})
	deviceSnapshot := device.Snapshot()
	if deviceSnapshot.Authenticated || !deviceSnapshot.Login.Active ||
		deviceSnapshot.Login.URL != "https://login.example/device" ||
		deviceSnapshot.Login.UserCode != "ABCD-EFGH" ||
		deviceSnapshot.Warning != "Use subscription authentication." {
		t.Fatalf("device snapshot = %#v", deviceSnapshot)
	}

	subscription, err := device.SubscribeSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()
	value, ok := subscription.Next(context.Background())
	if !ok {
		t.Fatal("normalized initial snapshot was not delivered")
	}
	if got, ok := value.(auth.Snapshot); !ok || got.Login.UserCode != "ABCD-EFGH" || got.Warning == "" {
		t.Fatalf("normalized stream value = %#v", value)
	}
}

func TestAuthExternalBindingDeclaresProviderOwnedAuthentication(t *testing.T) {
	binding := auth.NewExternalBinding(service.ProviderAntigravity)
	if binding.ID() != service.ProviderAntigravity || binding.Flow() != auth.FlowExternal {
		t.Fatalf("binding identity = (%q, %q)", binding.ID(), binding.Flow())
	}
	if binding.Available() || binding.Authenticated() || binding.Status() != nil {
		t.Fatalf("external binding unexpectedly exposes managed auth: %#v", binding)
	}
	if snapshot := binding.Snapshot(); snapshot.Authenticated || snapshot.Login.Active {
		t.Fatalf("external snapshot = %#v", snapshot)
	}
	if _, err := binding.SubscribeSnapshots(); !errors.Is(err, auth.ErrUnsupportedFlow) {
		t.Fatalf("SubscribeSnapshots error = %v, want ErrUnsupportedFlow", err)
	}
	if _, err := binding.Subscribe(); !errors.Is(err, auth.ErrUnsupportedFlow) {
		t.Fatalf("Subscribe error = %v, want ErrUnsupportedFlow", err)
	}
}

func TestAuthAPIKeyBindingExposesManagedStatusWithoutCredential(t *testing.T) {
	store := &authAPIKeyTestStore{keys: map[service.ProviderID]string{}}
	svc, err := auth.NewAPIKeyService(context.Background(), service.ProviderID("minimax"), store, nil, authAllowAccountUse{})
	if err != nil {
		t.Fatal(err)
	}
	binding := auth.NewAPIKeyBinding(service.ProviderID("minimax"), svc)
	if binding.Flow() != auth.FlowAPIKey || !binding.Available() || binding.Authenticated() {
		t.Fatalf("binding = %#v", binding)
	}
	if err := binding.SetAPIKey(context.Background(), "private-key"); err != nil {
		t.Fatal(err)
	}
	if snapshot := binding.Snapshot(); !snapshot.Authenticated || snapshot.Login.Active {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if status, ok := binding.Status().(auth.APIKeyStatus); !ok || !status.Authenticated {
		t.Fatalf("status = %#v", binding.Status())
	}
	if err := binding.DeleteAPIKey(context.Background()); err != nil {
		t.Fatal(err)
	}
	if binding.Authenticated() {
		t.Fatal("binding stayed authenticated after delete")
	}
}

func TestAuthCodeBindingClassifiesConfiguredInputErrors(t *testing.T) {
	required := errors.New("code required")
	noSession := errors.New("no session")
	binding := auth.NewCodeBinding(service.ProviderClaude, auth.NewCodeService(auth.CodeConfig{
		CodeRequired: required,
		NoSession:    noSession,
	}))

	for _, err := range []error{required, fmt.Errorf("wrapped: %w", noSession)} {
		if !binding.IsCodeInputError(err) {
			t.Fatalf("IsCodeInputError(%v) = false", err)
		}
	}
	if binding.IsCodeInputError(errors.New("internal")) {
		t.Fatal("unexpected error classified as caller input")
	}
}

func TestAuthUnavailableBindingRejectsSubscription(t *testing.T) {
	binding := auth.NewCodeBinding(service.ProviderClaude, nil)
	if binding.Available() {
		t.Fatal("nil service binding is available")
	}
	if _, err := binding.Subscribe(); !errors.Is(err, auth.ErrUnsupportedFlow) {
		t.Fatalf("Subscribe error = %v, want ErrUnsupportedFlow", err)
	}
}
