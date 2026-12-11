package service

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// installLog redacts before retaining output. A possible secret prefix is held
// between writes so polling cannot expose a secret split across pipe chunks.
// Its owner holds the run mutex for every call.
type installLog struct {
	secrets []string
	pending string
	text    string
}

// installANSI matches terminal escape sequences, which a snapshot drops.
var installANSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// protect adds application's secret inputs, as given and as they appear
// base64- or JSON-encoded, to the values the log masks.
func (l *installLog) protect(application Application, env map[string]string) {
	for _, variable := range application.Env {
		if !variable.Secret || env[variable.Key] == "" {
			continue
		}
		value := env[variable.Key]
		encoded, _ := json.Marshal(value)
		l.secrets = append(l.secrets, value, base64.StdEncoding.EncodeToString([]byte(value)), string(encoded[1:len(encoded)-1]))
	}
	sort.Slice(l.secrets, func(i, j int) bool { return len(l.secrets[i]) > len(l.secrets[j]) })
}

// write appends redacted text.
func (l *installLog) write(text string) {
	l.append(l.redactChunk(text))
}

// redactChunk masks every secret in the pending text, holding back a tail
// that may be the start of a secret split across writes.
func (l *installLog) redactChunk(text string) string {
	l.pending += text
	var clean strings.Builder
	i := 0
	for i < len(l.pending) {
		matched := false
		for _, secret := range l.secrets {
			if strings.HasPrefix(l.pending[i:], secret) {
				clean.WriteString("[redacted]")
				i += len(secret)
				matched = true
				break
			}
			if strings.HasPrefix(secret, l.pending[i:]) {
				l.pending = l.pending[i:]
				return clean.String()
			}
		}
		if !matched {
			clean.WriteByte(l.pending[i])
			i++
		}
	}
	l.pending = ""
	return clean.String()
}

// finish masks a held-back tail, which may have been part of a secret.
func (l *installLog) finish() {
	if l.pending != "" {
		l.append("[redacted]")
		l.pending = ""
	}
}

// append adds text, keeping only the last applications.InstallLogLimit bytes.
func (l *installLog) append(text string) {
	l.text += text
	if len(l.text) > applications.InstallLogLimit {
		l.text = l.text[len(l.text)-applications.InstallLogLimit:]
	}
}

// snapshot returns the log as printable text.
func (l *installLog) snapshot() string {
	return strings.ToValidUTF8(installANSI.ReplaceAllString(strings.ReplaceAll(l.text, "\r", "\n"), ""), "")
}

// redact returns text masked with this log's secrets.
func (l *installLog) redact(text string) string {
	copy := installLog{secrets: l.secrets}
	copy.write(text)
	copy.finish()
	return copy.snapshot()
}

// redactInstanceError masks text for an instance record. Instance errors
// retain a prefix and tail, unlike the rolling live log.
// Mask the full message before either bound can split a secret.
func (l *installLog) redactInstanceError(text string) string {
	copy := installLog{secrets: l.secrets}
	copy.text = copy.redactChunk(text)
	if copy.pending != "" {
		copy.text += "[redacted]"
	}
	return boundedInstanceError(copy.snapshot())
}
