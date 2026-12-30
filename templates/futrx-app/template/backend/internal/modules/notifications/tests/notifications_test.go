package tests

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"app/internal/core/schedule"
	"app/internal/modules/notifications/service"
	"app/internal/modules/notifications/storage"
	"app/internal/modules/notifications/types"
)

// Stands in for the push services, so tests never reach the internet.
type pushService struct {
	status int
	calls  int
}

func (p *pushService) RoundTrip(*http.Request) (*http.Response, error) {
	p.calls++
	return &http.Response{StatusCode: p.status, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func device(t *testing.T, endpoint string) types.Device {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return types.Device{Endpoint: endpoint, Keys: types.Keys{P256dh: encode(key.PublicKey().Bytes()), Auth: encode(make([]byte, 16))}}
}

func TestSendAndForgetDevicesThatAreGone(t *testing.T) {
	file := storage.File{Path: filepath.Join(t.TempDir(), "push.json")}
	push := &pushService{status: http.StatusCreated}
	notifications, err := service.New(file, &http.Client{Transport: push})
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "https://web.push.apple.com/abc"
	if err := notifications.Subscribe(device(t, endpoint)); err != nil {
		t.Fatal(err)
	}
	message := schedule.Message{Title: "Hello", Body: "There", Tag: "hello"}
	if count, err := notifications.Send(context.Background(), message); err != nil || count != 1 || push.calls != 1 {
		t.Fatalf("sent to %d devices in %d calls, %v", count, push.calls, err)
	}
	info, err := os.Stat(file.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("others can read the keys: %v %v", info.Mode(), err)
	}

	reopened, err := service.New(file, &http.Client{Transport: push})
	if err != nil || !reopened.Knows(endpoint) || reopened.PublicKey() != notifications.PublicKey() {
		t.Fatal("the device or the keys were lost in a restart")
	}
	push.status = http.StatusGone
	if count, err := reopened.Send(context.Background(), message); err != nil || count != 0 || reopened.Knows(endpoint) {
		t.Fatalf("a device that is gone was kept: %d %v", count, err)
	}
}

// Run with go test -race. A device can renew its subscription while other requests use the keys.
func TestRenewWhileSendingAndReadingKey(t *testing.T) {
	file := storage.File{Path: filepath.Join(t.TempDir(), "push.json")}
	push := &pushService{status: http.StatusCreated}
	notifications, err := service.New(file, &http.Client{Transport: push})
	if err != nil {
		t.Fatal(err)
	}
	phone := device(t, "https://web.push.apple.com/abc")
	if err := notifications.Subscribe(phone); err != nil {
		t.Fatal(err)
	}
	key := notifications.PublicKey()
	var work sync.WaitGroup
	work.Go(func() {
		for range 20 {
			if err := notifications.Subscribe(phone); err != nil {
				t.Error(err)
				return
			}
		}
	})
	work.Go(func() {
		for range 20 {
			if notifications.PublicKey() != key || !notifications.Knows(phone.Endpoint) {
				t.Error("renewal changed the key or lost the device")
				return
			}
		}
	})
	for range 10 {
		if count, err := notifications.Send(t.Context(), schedule.Message{Title: "Hello"}); err != nil || count != 1 {
			t.Errorf("sent to %d devices, %v", count, err)
		}
	}
	work.Wait()
}

func TestOnlyRealPushServices(t *testing.T) {
	notifications, err := service.New(storage.File{Path: filepath.Join(t.TempDir(), "push.json")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{
		"http://web.push.apple.com/abc", "https://localhost/abc", "https://169.254.169.254/", "https://evil.com/push.apple.com",
		"https://notpush.apple.com.evil.com/", "https://web.push.apple.com:8443/", "https://user@web.push.apple.com/", "",
	} {
		if notifications.Subscribe(device(t, endpoint)) == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
}
