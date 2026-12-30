// Package types holds what the notification layers pass to each other.
package types

import "time"

// Device is a phone or computer that turned notifications on.
type Device struct {
	Endpoint string    `json:"endpoint"`
	Keys     Keys      `json:"keys"`
	AddedAt  time.Time `json:"addedAt"`
}

// Keys encrypt the message, so the push service in between cannot read it.
type Keys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// Saved is everything in push.json.
type Saved struct {
	PublicKey  string   `json:"publicKey"`
	PrivateKey string   `json:"privateKey"`
	Devices    []Device `json:"devices"`
}
