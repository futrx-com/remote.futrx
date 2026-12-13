package service

import "time"

// Grant is a share token exchanged for a share pass: the value of the share
// cookie and when the link it came from expires.
type Grant struct {
	Pass      string
	ExpiresAt time.Time
}
