// Package expo sends app notifications through Expo's APNs and FCM relay.
package expo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
)

// webSender provides the browser delivery path and VAPID public key.
type webSender interface {
	PublicKey() string
	Send(context.Context, push.Subscription, []byte, bool) error
}

// Client routes native devices through Expo and browser devices through Web Push.
type Client struct {
	web    webSender
	origin string
	http   *http.Client
}

// NewClient creates a native push sender with bounded HTTPS requests.
func NewClient(web webSender, origin string) *Client {
	return &Client{
		web:    web,
		origin: origin,
		http: &http.Client{
			Timeout:       8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// PublicKey returns the browser sender’s VAPID key.
func (c *Client) PublicKey() string { return c.web.PublicKey() }

// Send queues a notification using the device’s registered transport.
func (c *Client) Send(ctx context.Context, sub push.Subscription, payload []byte, urgent bool) error {
	if !sub.IsExpo() {
		return c.web.Send(ctx, sub, payload, urgent)
	}
	var notification struct {
		Kind   string `json:"kind"`
		ChatID string `json:"chatId"`
	}
	if err := json.Unmarshal(payload, &notification); err != nil {
		return errors.New("invalid native notification payload")
	}
	// Message text and project names stay on the Remote server.
	body := "A chat has activity."
	if notification.Kind == push.KindTest {
		body = push.TestNotificationBody
	} else if urgent {
		body = "An agent is waiting for your answer."
	}
	priority := "default"
	if urgent {
		priority = "high"
	}
	message, err := json.Marshal(map[string]any{
		"to": sub.Endpoint, "title": "Remote", "body": body, "sound": "default",
		"channelId": "remote", "priority": priority, "ttl": 3600,
		"data": map[string]string{"chatId": notification.ChatID, "origin": c.origin},
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, push.ExpoSendEndpoint, bytes.NewReader(message))
	if err != nil {
		return errors.New("could not create native push request")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return errors.New("native push provider unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("native push provider rejected the request")
	}
	var result struct {
		Data struct {
			Status  string
			Details struct{ Error string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&result); err != nil {
		return errors.New("invalid native push response")
	}
	if result.Data.Status == "ok" {
		return nil
	}
	if result.Data.Details.Error == "DeviceNotRegistered" {
		return push.ErrGone
	}
	return errors.New("native push provider rejected delivery")
}
