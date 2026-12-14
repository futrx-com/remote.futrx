package lxd

import (
	"strconv"
	"strings"
)

// SplitListenerAddr parses an `ss` Local-Address column.
// Accepts "0.0.0.0:3000", "127.0.0.1:53", "127.0.0.53%lo:53", "[::]:22",
// "[::1]:53", "*:3000". Returns the bare host (no brackets, no %iface)
// and the integer port.
//
// It lives here because both the container listener scanner and the host port
// allocator read the same column from the same tool, and a second parser of it
// would be a second thing to fix when a layout surprises us.
func SplitListenerAddr(addr string) (string, int, bool) {
	colon := strings.LastIndex(addr, ":")
	if colon < 0 {
		return "", 0, false
	}
	host := addr[:colon]
	portStr := addr[colon+1:]
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	if i := strings.Index(host, "%"); i >= 0 {
		host = host[:i]
	}
	if host == "*" {
		host = "0.0.0.0"
	}
	return host, port, true
}
