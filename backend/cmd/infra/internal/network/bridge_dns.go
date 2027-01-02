package network

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// BridgeDNS pins the public API hostname to the host's LXD gateway without
// changing TLS. Only the marked block of the bridge's raw.dnsmasq is owned by
// Remote; other settings survive. no-hosts stops exposing the host's
// /etc/hosts aliases to project containers, while LXD's DHCP records and
// explicit custom host-records still work.
type BridgeDNS struct {
	// Runner runs lxc and dig.
	Runner host.Runner
	// Wildcard also resolves app and preview subdomains on a local install.
	Wildcard bool
	// Sleep waits between verification attempts.
	Sleep func(time.Duration)
	// Attempts bounds the verification queries.
	Attempts int
}

const (
	// bridgeDNSBegin opens the Remote-owned raw.dnsmasq block.
	bridgeDNSBegin = "# BEGIN remote.futrx container API DNS"
	// bridgeDNSEnd closes the Remote-owned raw.dnsmasq block.
	bridgeDNSEnd = "# END remote.futrx container API DNS"
	// bridgeDNSAttempts is how often the bridge resolver is queried before
	// giving up.
	bridgeDNSAttempts = 5
)

// bridgeHostnamePattern rejects config delimiters, newlines and anything else
// that could escape the dnsmasq host-record line.
var bridgeHostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$`)

// NewBridgeDNS returns a BridgeDNS that waits one second between five
// verification attempts.
func NewBridgeDNS(r host.Runner) BridgeDNS {
	return BridgeDNS{Runner: r, Sleep: time.Sleep, Attempts: bridgeDNSAttempts}
}

// Ensure writes the managed block for hostname → address into the bridge's
// raw.dnsmasq when it differs, then queries the resolver containers use until
// hostname resolves only to address with no AAAA answer. On a failed
// verification the previous configuration is restored.
func (b BridgeDNS) Ensure(ctx context.Context, bridge, hostname, address string) error {
	if !bridgeHostnamePattern.MatchString(hostname) || !validBridgeIPv4(address) {
		return errors.New("Invalid container API DNS hostname or bridge IPv4 address.")
	}
	out, err := b.Runner.Output(ctx, host.Cmd("lxc", "network", "get", bridge, "raw.dnsmasq"))
	if err != nil {
		return fmt.Errorf("Could not read %s raw.dnsmasq.", bridge)
	}
	previous := strings.TrimRight(out, "\n")
	unmanaged, ok := stripManagedBlock(previous)
	if !ok {
		return fmt.Errorf("Malformed Remote DNS block in %s raw.dnsmasq.", bridge)
	}
	merged := bridgeDNSBegin + "\nno-hosts\nhost-record=" + hostname + "," + address + "\n"
	if b.Wildcard {
		// Keep other record types (particularly AAAA) off upstream resolvers.
		merged += "local=/" + hostname + "/\naddress=/" + hostname + "/" + address + "\n"
	}
	merged += bridgeDNSEnd
	if unmanaged != "" {
		merged = unmanaged + "\n" + merged
	}
	changed := merged != previous
	if changed {
		// LXD applies the setting and reloads its network DNS service.
		if err := b.Runner.Run(ctx, host.Cmd("lxc", "network", "set", bridge, "raw.dnsmasq", merged)); err != nil {
			return fmt.Errorf("Could not configure %s container API DNS.", bridge)
		}
	}

	attempts := b.Attempts
	if attempts <= 0 {
		attempts = bridgeDNSAttempts
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		if b.resolvesOnlyTo(ctx, hostname, address) {
			return nil
		}
		if attempt < attempts && b.Sleep != nil {
			b.Sleep(time.Second)
		}
	}
	message := fmt.Sprintf("Bridge DNS verification failed: %s must resolve only to %s (no AAAA).\nInspect: dig @%s %s A; dig @%s %s AAAA",
		hostname, address, address, hostname, address, hostname)
	if changed {
		if err := b.Runner.Run(ctx, host.Cmd("lxc", "network", "set", bridge, "raw.dnsmasq", previous)); err != nil {
			message += fmt.Sprintf("\nCould not restore previous %s raw.dnsmasq; inspect the network configuration.", bridge)
		}
	}
	return errors.New(message)
}

// resolvesOnlyTo queries the exact resolver advertised to containers, not the
// host's NSS. A host-record with only IPv4 must also suppress upstream AAAA
// answers.
func (b BridgeDNS) resolvesOnlyTo(ctx context.Context, hostname, address string) bool {
	ipv4, err := b.dig(ctx, address, hostname, "A")
	if err != nil {
		return false
	}
	ipv6, err := b.dig(ctx, address, hostname, "AAAA")
	if err != nil {
		return false
	}
	if !strings.Contains(ipv4, "status: NOERROR,") || !strings.Contains(ipv6, "status: NOERROR,") {
		return false
	}
	var answers []string
	for _, fields := range answerRecords(ipv4) {
		answers = append(answers, field(fields, 3)+" "+field(fields, 4))
	}
	return strings.Join(answers, "\n") == "A "+address && len(answerRecords(ipv6)) == 0
}

// dig asks server for one record type of hostname.
func (b BridgeDNS) dig(ctx context.Context, server, hostname, kind string) (string, error) {
	return b.Runner.Output(ctx, host.Cmd("dig", "@"+server, hostname+".", kind,
		"+time=1", "+tries=1", "+noall", "+comments", "+answer"))
}

// stripManagedBlock removes the Remote-owned block from a raw.dnsmasq value.
// It refuses malformed ownership markers rather than discarding custom
// config.
func stripManagedBlock(value string) (string, bool) {
	managed := false
	var kept []string
	for _, line := range strings.Split(value, "\n") {
		switch {
		case line == bridgeDNSBegin:
			if managed {
				return "", false
			}
			managed = true
		case line == bridgeDNSEnd:
			if !managed {
				return "", false
			}
			managed = false
		case !managed:
			kept = append(kept, line)
		}
	}
	if managed {
		return "", false
	}
	return strings.TrimRight(strings.Join(kept, "\n"), "\n"), true
}

// validBridgeIPv4 accepts a dotted IPv4 address that is not unset, loopback,
// multicast or reserved, rejecting LXD's "none" and "auto" settings.
func validBridgeIPv4(address string) bool {
	parts := strings.Split(address, ".")
	if len(parts) != 4 {
		return false
	}
	octets := make([]int, 4)
	for i, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return false
		}
		value, err := strconv.Atoi(part)
		if err != nil || value > 255 {
			return false
		}
		octets[i] = value
	}
	return octets[0] != 0 && octets[0] != 127 && octets[0] < 224
}

// answerRecords returns the whitespace-split fields of each non-comment,
// non-empty line of dig output.
func answerRecords(output string) [][]string {
	var records [][]string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, ";") {
			continue
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			records = append(records, fields)
		}
	}
	return records
}

// field returns fields[i], or "" when the line is shorter.
func field(fields []string, i int) string {
	if i < len(fields) {
		return fields[i]
	}
	return ""
}
