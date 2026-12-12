package main

// The --report file and the GitHub annotations. They describe each failure
// the way the frontend check does: the file and line, the code on that line,
// a title, why, how to fix it, and the guideline it breaks. CI turns both
// reports into pull request comments with one script
// (.github/scripts/ci-report.cjs).

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Paths as the pull request sees them, relative to the repository root.
const (
	repoBackendDir   = "backend"
	repoGuidePath    = ".development/guardrails/backend/README.md"
	repoBaselinePath = ".development/guardrails/backend/architecture/architecture-baseline.json"
	guideName        = "Backend guardrails"
)

// staleSection and staleQuote are the guideline a fixed baseline entry that
// is still listed breaks.
const (
	staleSection = "Run the architecture check"
	staleQuote   = "`--prune` only removes entries; never add one by hand."
)

// problem is one failure in the report. File, Line, and Code are null when
// they do not apply, such as for a missing folder.
type problem struct {
	File      *string    `json:"file"`
	Line      *int       `json:"line"`
	Code      *string    `json:"code"`
	Rule      string     `json:"rule"`
	Title     string     `json:"title"`
	Why       string     `json:"why"`
	Fix       string     `json:"fix"`
	Guardrail *guardrail `json:"guardrail"`
}

// guardrail is the guideline a problem breaks: a sentence of the README,
// the section it is in, and where to link.
type guardrail struct {
	Guide   string `json:"guide"`
	Path    string `json:"path"`
	Section string `json:"section"`
	Anchor  string `json:"anchor"`
	Quote   string `json:"quote"`
}

// failures turns new violations, fixed baseline entries, and quotes missing
// from the README into report problems.
func failures(root string, fresh, stale []Violation, missingQuotes []string) []problem {
	out := make([]problem, 0, len(fresh)+len(stale)+1)
	for _, v := range fresh {
		out = append(out, violationProblem(root, v))
	}
	for _, v := range stale {
		file := repoBaselinePath
		out = append(out, problem{
			File:      &file,
			Rule:      "baseline: " + v.key(),
			Title:     "Baseline lists a violation that is fixed",
			Why:       fmt.Sprintf("`%s` in %s%s no longer occurs.", v.Rule, v.Path, detailSuffix(v.Detail)),
			Fix:       fmt.Sprintf("Run `%s` from `backend/` to remove it from the baseline.", pruneCommand),
			Guardrail: newGuardrail(staleSection, staleQuote),
		})
	}
	if len(missingQuotes) > 0 {
		out = append(out, problem{
			Rule:  "guide quotes",
			Title: "The backend guardrails no longer contain a quoted guideline",
			Why:   "Pull request comments quote these sentences: " + strings.Join(missingQuotes, "; "),
			Fix:   "Update the quote in the checker's rules.go to the README's new wording.",
		})
	}
	return out
}

// violationProblem describes a violation in the backend module at root.
func violationProblem(root string, v Violation) problem {
	r := rules[v.Rule]
	file := repoBackendDir + "/" + v.Path
	p := problem{
		File:      &file,
		Rule:      v.Rule + ": " + v.Detail,
		Title:     capitalize(r.title),
		Why:       sentence(v.Message),
		Fix:       r.fix,
		Guardrail: newGuardrail(r.section, r.quote),
	}
	if p.Why == "" && v.Detail != "" {
		p.Why = "Found `" + v.Detail + "` here."
	}
	if v.Line > 0 {
		line := v.Line
		p.Line = &line
		if code := sourceLine(filepath.Join(root, filepath.FromSlash(v.Path)), line); code != "" {
			p.Code = &code
		}
	}
	return p
}

// newGuardrail links a sentence of the backend guardrails README.
func newGuardrail(section, quote string) *guardrail {
	if quote == "" {
		return nil
	}
	return &guardrail{Guide: guideName, Path: repoGuidePath, Section: section, Anchor: anchorOf(section), Quote: quote}
}

// writeReport writes the problems as the JSON CI reads.
func writeReport(file string, problems []problem) error {
	data, err := json.MarshalIndent(struct {
		Problems []problem `json:"problems"`
	}{problems}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// annotate prints each problem as a GitHub error annotation. They name the
// file and line in their text instead of attaching to it: on pull requests
// each problem gets a review comment on its line, and an annotation there
// too would mark the line twice.
func annotate(w io.Writer, problems []problem) {
	plain := strings.NewReplacer("`", "").Replace
	for _, p := range problems {
		where := ""
		if p.File != nil {
			where = *p.File
			if p.Line != nil {
				where += fmt.Sprintf(":%d", *p.Line)
			}
			where += ": "
		}
		message := where + p.Title
		if p.Why != "" {
			message = where + p.Why
		}
		message += "\n\nHow to fix: " + p.Fix
		fmt.Fprintf(w, "::error title=%s::%s\n",
			escapeProperty("Architecture: "+plain(p.Title)), escapeData(plain(message)))
	}
}

// checkGuideQuotes returns each rule's quote that its section of the README
// at file no longer contains, word for word.
func checkGuideQuotes(file string) ([]string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read the backend guardrails (pass --guide): %w", err)
	}
	sections := sectionTexts(string(data))
	quoted := map[string]bool{}
	var missing []string
	check := func(section, quote string) {
		key := section + "\x00" + quote
		if quoted[key] {
			return
		}
		quoted[key] = true
		if !strings.Contains(sections[section], quote) {
			missing = append(missing, fmt.Sprintf("%q (%s)", quote, section))
		}
	}
	for _, id := range ruleOrder {
		check(rules[id].section, rules[id].quote)
	}
	check(staleSection, staleQuote)
	sort.Strings(missing)
	return missing, nil
}

// headingRE matches the ## and ### headings sections are named by.
var headingRE = regexp.MustCompile(`(?m)^#{2,3} (.+)$`)

// sectionTexts maps each ## or ### heading to its text up to the next one,
// with whitespace collapsed so wrapped lines still match a quote.
func sectionTexts(markdown string) map[string]string {
	out := map[string]string{}
	matches := headingRE.FindAllStringSubmatchIndex(markdown, -1)
	for i, m := range matches {
		end := len(markdown)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		name := strings.TrimSpace(markdown[m[2]:m[3]])
		out[name] = strings.Join(strings.Fields(markdown[m[1]:end]), " ")
	}
	return out
}

// anchorOf returns the link anchor GitHub builds from a heading:
// "Tests and coverage" becomes "tests-and-coverage".
func anchorOf(section string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(section) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sourceLine returns line n of file, trimmed and at most 200 bytes, or ""
// when it cannot be read.
func sourceLine(file string, n int) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	if n < 1 || n > len(lines) {
		return ""
	}
	line := strings.TrimSpace(lines[n-1])
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}

// plainWordRE matches text that starts with an ordinary lowercase word, not
// code such as init() or service/service.go.
var plainWordRE = regexp.MustCompile(`^[a-z]+( |$)`)

// capitalize upper-cases the first letter of text that starts with a plain
// word, and leaves text that starts with code as it is.
func capitalize(s string) string {
	if !plainWordRE.MatchString(s) {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// sentence capitalizes a violation message and ends it with a period.
func sentence(s string) string {
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}
	return capitalize(s) + "."
}

// escapeData escapes a GitHub workflow command's message.
func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

// escapeProperty escapes a GitHub workflow command's property value.
func escapeProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
