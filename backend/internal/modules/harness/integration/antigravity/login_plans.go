package antigravity

import (
	"regexp"
	"strconv"
	"strings"
)

// planNumberPrompt ends agy's menu without a newline. A partial terminal
// read must never offer just the first few plans.
var planNumberPrompt = regexp.MustCompile(`^Enter plan number \(1-([1-9][0-9]*), or q to cancel\):$`)

// loginPlans reads only the numbered rows between the plan header and
// the prompt. The login URL, echoed code and account email stay private.
func loginPlans(output string) []string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	match := planNumberPrompt.FindStringSubmatch(strings.TrimSpace(lines[len(lines)-1]))
	if match == nil {
		return nil
	}
	count, err := strconv.Atoi(match[1])
	if err != nil || count > len(lines)-2 {
		return nil
	}
	first := len(lines) - count - 1
	header := strings.TrimSpace(lines[first-1])
	if header != "Select a plan:" && !(strings.HasPrefix(header, "Select a plan for ") && strings.HasSuffix(header, ":")) {
		return nil
	}
	plans := make([]string, count)
	for i, line := range lines[first : first+count] {
		label, ok := strings.CutPrefix(strings.TrimSpace(line), strconv.Itoa(i+1)+". ")
		label = strings.TrimSpace(label)
		if !ok || label == "" || strings.ContainsAny(label, "\r\x00\x1b") {
			return nil
		}
		plans[i] = label
	}
	return plans
}
