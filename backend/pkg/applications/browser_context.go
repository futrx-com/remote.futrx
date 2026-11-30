package applications

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

const BrowserAccessTokenKey = "BROWSER_ACCESS_TOKEN"

var browserDeviceID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// BrowserContextID derives the same per-user, per-profile ID for the Browser
// ticket and the agent turn. The device ID is never used as an identity.
func BrowserContextID(token, email, device string) string {
	if token == "" || !browserDeviceID.MatchString(device) {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("context:" + email + "\x00" + device))
	return hex.EncodeToString(mac.Sum(nil))
}
