// Command check-architecture enforces the backend layout described in
// backend/GUARDRAILS.md. Run it from backend/:
//
//	go run ./cmd/check-architecture                          fail on new violations
//	go run ./cmd/check-architecture --all                    also list known violations
//	go run ./cmd/check-architecture --all --feature chat     only that feature
//	go run ./cmd/check-architecture --prune                  drop fixed baseline entries
//
// guardrails/architecture-baseline.json lists the violations that existed when
// a rule was introduced. --prune only ever removes entries. New violations
// must be fixed, never added to the baseline.
//
// TestArchitecture runs the same check inside `go test ./...`.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const baselineFile = "guardrails/architecture-baseline.json"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-architecture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "backend module directory")
	listAll := flags.Bool("all", false, "also list violations already in the baseline")
	feature := flags.String("feature", "", "with --all, list only this feature's violations")
	prune := flags.Bool("prune", false, "remove fixed violations from the baseline")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	current, err := check(*root)
	if err != nil {
		fmt.Fprintln(stderr, "check-architecture:", err)
		return 2
	}

	baselinePath := filepath.Join(*root, baselineFile)
	baseline, exists, err := loadBaseline(baselinePath)
	if err != nil {
		fmt.Fprintln(stderr, "check-architecture:", err)
		return 2
	}

	if !exists {
		fmt.Fprintf(stderr, "check-architecture: %s is missing.\n", baselineFile)
		return 2
	}

	fresh, known, stale := compare(current, baseline)
	if *prune && len(stale) > 0 {
		if err := saveBaseline(baselinePath, known); err != nil {
			fmt.Fprintln(stderr, "check-architecture:", err)
			return 2
		}
		fmt.Fprintf(stdout, "Removed %d fixed entries from %s.\n\n", len(stale), baselineFile)
		stale = nil
	}

	report(stdout, fresh, known, stale, *listAll, *feature)
	if len(fresh) > 0 || len(stale) > 0 {
		return 1
	}
	return 0
}

func report(w io.Writer, fresh, known, stale []Violation, listAll bool, feature string) {
	if len(fresh) > 0 {
		fmt.Fprintf(w, "%d new architecture violation(s). Fix them; the baseline does not accept new entries.\n\n", len(fresh))
		printGrouped(w, fresh)
	}
	if len(stale) > 0 {
		fmt.Fprintf(w, "%d baseline entries are fixed. Run `go run ./cmd/check-architecture --prune` to remove them:\n", len(stale))
		for _, v := range stale {
			fmt.Fprintf(w, "  %s  %s%s\n", v.Rule, v.Path, detailSuffix(v.Detail))
		}
		fmt.Fprintln(w)
	}
	if listAll {
		listed := known
		if feature != "" {
			listed = nil
			prefix := featuresDir + "/" + feature + "/"
			for _, v := range known {
				if strings.HasPrefix(v.Path, prefix) {
					listed = append(listed, v)
				}
			}
		}
		if len(listed) > 0 {
			fmt.Fprintf(w, "Known violations (in the baseline):\n\n")
			printGrouped(w, listed)
		}
	}

	if len(fresh) == 0 && len(stale) == 0 {
		fmt.Fprint(w, "Architecture check passed.")
	} else {
		fmt.Fprint(w, "Architecture check failed.")
	}
	fmt.Fprintf(w, " %s\n", baselineSummary(known))
	if !listAll && len(known) > 0 {
		fmt.Fprintln(w, "Add --all to list known violations, --feature <name> to narrow.")
	}
}

// printGrouped prints violations by rule, in the order rules are documented.
// Frozen legacy files are summarised per folder; listing each would bury the
// rest of the report.
func printGrouped(w io.Writer, violations []Violation) {
	byRule := map[string][]Violation{}
	for _, v := range violations {
		byRule[v.Rule] = append(byRule[v.Rule], v)
	}
	for _, id := range ruleOrder {
		group := byRule[id]
		if len(group) == 0 {
			continue
		}
		r := rules[id]
		fmt.Fprintf(w, "%s: %s (%d)\n", id, r.title, len(group))
		fmt.Fprintf(w, "  Fix: %s\n", r.fix)
		if id == ruleLegacyFreeze && len(group) > 20 {
			for _, line := range legacyCounts(group) {
				fmt.Fprintf(w, "  %s\n", line)
			}
		} else {
			for _, v := range group {
				text := v.Message
				if text == "" {
					text = v.Detail
				}
				if text != "" {
					fmt.Fprintf(w, "  %s: %s\n", v.Path, text)
				} else {
					fmt.Fprintf(w, "  %s\n", v.Path)
				}
			}
		}
		fmt.Fprintln(w)
	}
}

func baselineSummary(known []Violation) string {
	legacy := 0
	for _, v := range known {
		if v.Rule == ruleLegacyFreeze {
			legacy++
		}
	}
	other := len(known) - legacy
	return fmt.Sprintf("Baseline: %d legacy files left to migrate, %d other known violations.", legacy, other)
}

func legacyCounts(violations []Violation) []string {
	counts := map[string]int{}
	for _, v := range violations {
		parts := strings.SplitN(v.Path, "/", 3)
		folder := v.Path
		if len(parts) == 3 {
			folder = parts[0] + "/" + parts[1]
		}
		counts[folder]++
	}
	folders := make([]string, 0, len(counts))
	for folder := range counts {
		folders = append(folders, folder)
	}
	sort.Strings(folders)
	lines := make([]string, 0, len(folders))
	for _, folder := range folders {
		lines = append(lines, fmt.Sprintf("%s/: %d files", folder, counts[folder]))
	}
	return lines
}

func detailSuffix(detail string) string {
	if detail == "" {
		return ""
	}
	return " (" + detail + ")"
}
