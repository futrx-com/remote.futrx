// Package service keeps the list of devices and sends to them.
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"app/internal/core/problem"
	"app/internal/core/schedule"
	"app/internal/modules/notifications/types"
)

const (
	maxDevices = 20
	// Push services want a contact address. This one says nothing about the user.
	contact = "admin@example.com"
	// An old reminder is no use.
	keepSeconds = 3 * 3600
)

// The push services of Apple, Google, Mozilla and Microsoft. The app sends nothing to any other address.
var (
	pushHosts = regexp.MustCompile(`(^|\.)(push\.apple\.com|fcm\.googleapis\.com|push\.services\.mozilla\.com|notify\.windows\.com)$`)
	validKey  = regexp.MustCompile(`^[\w-]{10,200}=*$`)
)

// Storage keeps what has to survive a restart.
type Storage interface {
	Load() (*types.Saved, error)
	Save(saved types.Saved) error
}

// Service implements schedule.Sender.
type Service struct {
	storage Storage
	client  *http.Client
	lock    sync.Mutex
	saved   types.Saved
}

// New loads the devices, and makes the push keys the first time. A nil client uses the usual one.
func New(storage Storage, client *http.Client) (*Service, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	service := &Service{storage: storage, client: client}
	saved, err := storage.Load()
	if err != nil {
		return nil, err
	}
	if saved != nil {
		service.saved = *saved
		return service, nil
	}
	if service.saved.PrivateKey, service.saved.PublicKey, err = webpush.GenerateVAPIDKeys(); err != nil {
		return nil, err
	}
	return service, storage.Save(service.saved)
}

// PublicKey is what a browser needs to turn notifications on.
func (s *Service) PublicKey() string { return s.saved.PublicKey }

// Knows says whether a device still gets notifications.
func (s *Service) Knows(endpoint string) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	return slices.ContainsFunc(s.saved.Devices, func(device types.Device) bool { return device.Endpoint == endpoint })
}

// Subscribe adds a device, or renews it.
func (s *Service) Subscribe(device types.Device) error {
	address, err := url.Parse(device.Endpoint)
	if err != nil || address.Scheme != "https" || address.Port() != "" || address.User != nil || !pushHosts.MatchString(address.Hostname()) ||
		len(device.Endpoint) > 1000 || !validKey.MatchString(device.Keys.P256dh) || !validKey.MatchString(device.Keys.Auth) {
		return problem.Invalid("This browser's notifications aren't supported.")
	}
	device.AddedAt = time.Now().UTC()
	return s.change(func(devices []types.Device) []types.Device {
		devices = append(without(devices, device.Endpoint), device)
		return devices[max(0, len(devices)-maxDevices):]
	})
}

// Unsubscribe removes a device.
func (s *Service) Unsubscribe(endpoint string) error {
	return s.change(func(devices []types.Device) []types.Device { return without(devices, endpoint) })
}

func (s *Service) change(edit func([]types.Device) []types.Device) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	next := s.saved
	next.Devices = edit(slices.Clone(s.saved.Devices))
	if err := s.storage.Save(next); err != nil {
		return err
	}
	// Only the list changes. PublicKey and push read the keys without the lock.
	s.saved.Devices = next.Devices
	return nil
}

func without(devices []types.Device, endpoint string) []types.Device {
	return slices.DeleteFunc(devices, func(device types.Device) bool { return device.Endpoint == endpoint })
}

// Send delivers to every device and says how many push services took it.
func (s *Service) Send(ctx context.Context, message schedule.Message) (int, error) {
	return s.sendTo(ctx, message, "")
}

// Test sends to one device only.
func (s *Service) Test(ctx context.Context, endpoint, appName string) error {
	count, err := s.sendTo(ctx, schedule.Message{Title: appName, Body: "Notifications work on this device.", URL: "/settings", Tag: "test"}, endpoint)
	if err == nil && count == 0 {
		err = problem.Unavailable("The notification couldn't be sent. Turn notifications off and on again.")
	}
	return err
}

func (s *Service) sendTo(ctx context.Context, message schedule.Message, only string) (int, error) {
	text, err := json.Marshal(message)
	if err != nil {
		return 0, err
	}
	s.lock.Lock()
	devices := slices.Clone(s.saved.Devices)
	s.lock.Unlock()
	count := 0
	for _, device := range devices {
		if only != "" && device.Endpoint != only {
			continue
		}
		gone, err := s.push(ctx, device, text, message.Tag)
		switch {
		case gone: // Notifications were turned off there, or the app was removed.
			if err := s.Unsubscribe(device.Endpoint); err != nil {
				return count, err
			}
		case err != nil:
			slog.Error("notification not sent", "error", err)
		default:
			count++
		}
	}
	return count, nil
}

func (s *Service) push(ctx context.Context, device types.Device, text []byte, tag string) (gone bool, err error) {
	response, err := webpush.SendNotificationWithContext(ctx, text,
		&webpush.Subscription{Endpoint: device.Endpoint, Keys: webpush.Keys{P256dh: device.Keys.P256dh, Auth: device.Keys.Auth}},
		&webpush.Options{
			HTTPClient: s.client, Subscriber: contact, VAPIDPublicKey: s.saved.PublicKey, VAPIDPrivateKey: s.saved.PrivateKey,
			TTL: keepSeconds, Urgency: webpush.UrgencyHigh, Topic: tag, // A newer one replaces it if the device was off.
		})
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone {
		return true, nil
	}
	if response.StatusCode >= 300 {
		reason, _ := io.ReadAll(io.LimitReader(response.Body, 200))
		return false, fmt.Errorf("push service answered %d: %s", response.StatusCode, reason)
	}
	return false, nil
}
