package push

import (
	"crypto/ecdh"
	"encoding/base64"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// Subscription is one browser's push registration. Endpoint identifies it;
// P256dh and Auth are the keys every payload for it is encrypted to.
type Subscription struct {
	Transport  string `json:"transport,omitempty"`
	Endpoint   string `json:"endpoint"`
	P256dh     string `json:"p256dh"`
	Auth       string `json:"auth"`
	UserAgent  string `json:"userAgent,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	LastSentAt int64  `json:"lastSentAt,omitempty"`
}

var expoTokenPattern = regexp.MustCompile(`^(ExponentPushToken|ExpoPushToken)\[[A-Za-z0-9_-]{1,256}\]$`)

// IsExpo reports whether the registration targets an Expo app installation.
func (s Subscription) IsExpo() bool { return s.Transport == ExpoTransport }

// Validate normalizes a subscription submitted by a browser and rejects
// anything that could not be a real Web Push registration.
func (s *Subscription) Validate() error {
	s.normalize()
	if s.IsExpo() {
		if !expoTokenPattern.MatchString(s.Endpoint) || s.P256dh != "" || s.Auth != "" {
			return ErrInvalidEndpoint
		}
		return nil
	}
	if s.Transport != "" {
		return ErrInvalidEndpoint
	}
	if err := validateSubscriptionEndpoint(s.Endpoint); err != nil {
		return err
	}
	return validateSubscriptionKeys(s.P256dh, s.Auth)
}

// normalize trims every field and caps the user agent's length.
func (s *Subscription) normalize() {
	s.Endpoint = strings.TrimSpace(s.Endpoint)
	s.P256dh = strings.TrimSpace(s.P256dh)
	s.Auth = strings.TrimSpace(s.Auth)
	s.UserAgent = truncate(strings.TrimSpace(s.UserAgent), MaxUserAgentLength)
}

// validateSubscriptionEndpoint returns ErrInvalidEndpoint unless rawEndpoint
// is an https URL on a public host, without credentials or a fragment.
func validateSubscriptionEndpoint(rawEndpoint string) error {
	endpoint, err := url.Parse(rawEndpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.Hostname() == "" {
		return ErrInvalidEndpoint
	}
	if len(rawEndpoint) > MaxEndpointLength || endpoint.User != nil || endpoint.Fragment != "" || endpoint.Opaque != "" {
		return ErrInvalidEndpoint
	}
	host := strings.TrimSuffix(strings.ToLower(endpoint.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ErrInvalidEndpoint
	}
	if address, parseErr := netip.ParseAddr(host); parseErr == nil &&
		(!address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() ||
			address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified()) {
		return ErrInvalidEndpoint
	}
	return nil
}

// validateSubscriptionKeys returns ErrInvalidKeys unless p256dh is a P-256
// public key and auth a 16-byte secret.
func validateSubscriptionKeys(p256dh, auth string) error {
	publicKey, err := decodeSubscriptionKey(p256dh)
	if err != nil || len(publicKey) != SubscriptionPublicKeyBytes {
		return ErrInvalidKeys
	}
	if _, err := ecdh.P256().NewPublicKey(publicKey); err != nil {
		return ErrInvalidKeys
	}
	authSecret, err := decodeSubscriptionKey(auth)
	if err != nil || len(authSecret) != SubscriptionAuthSecretBytes {
		return ErrInvalidKeys
	}
	return nil
}

// decodeSubscriptionKey decodes a key in any of the base64 alphabets browsers
// and libraries use, padded or not.
func decodeSubscriptionKey(value string) ([]byte, error) {
	for _, encoding := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		if decoded, err := encoding.DecodeString(value); err == nil {
			return decoded, nil
		}
	}
	return nil, ErrInvalidKeys
}

// truncate cuts value to at most limit bytes.
func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
