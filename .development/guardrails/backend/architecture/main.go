// Command check-architecture enforces the backend layout described in the
// backend guardrails (../README.md). It is its own module, so run it from
// backend/ with go -C, which works from this folder:
//
//	go -C ../.development/guardrails/backend/architecture run .                       fail on new violations
//	go -C ../.development/guardrails/backend/architecture run . --all                 also list known violations
//	go -C ../.development/guardrails/backend/architecture run . --all --module chat  only that module
//	go -C ../.development/guardrails/backend/architecture run . --prune               drop fixed baseline entries
//	go -C ../.development/guardrails/backend/architecture run . --report out.json     also write every failure as JSON
//
// architecture-baseline.json lists the violations that existed when a rule
// was introduced. --prune only ever removes entries. New violations must be
// fixed, never added to the baseline.
//
// In GitHub Actions every failure is also printed as an error annotation.
// CI posts the --report file on the pull request as review comments on the
// problem lines (.github/scripts/ci-report.cjs).
//
// TestArchitecture runs the same check inside this module's `go test ./...`.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// The defaults are relative to this folder, where go -C runs the command.
const (
	baselineFile = "architecture-baseline.json"
	defaultRoot  = "../../../../backend"
	defaultGuide = "../README.md"
	pruneCommand = "go -C ../.development/guardrails/backend/architecture run . --prune"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-architecture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", defaultRoot, "backend module directory")
	baselinePath := flags.String("baseline", baselineFile, "baseline of known violations")
	guide := flags.String("guide", defaultGuide, "backend guardrails README, whose sentences the rules quote")
	reportPath := flags.String("report", "", "also write every failure as JSON to this file, for CI")
	listAll := flags.Bool("all", false, "also list violations already in the baseline")
	module := flags.String("module", "", "with --all, list only this module's violations")
	flags.StringVar(module, "feature", "", "alias for --module")
	prune := flags.Bool("prune", false, "remove fixed violations from the baseline")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	current, err := check(*root)
	if err != nil {
		fmt.Fprintln(stderr, "check-architecture:", err)
		return 2
	}

	baseline, exists, err := loadBaseline(*baselinePath)
	if err != nil {
		fmt.Fprintln(stderr, "check-architecture:", err)
		return 2
	}

	if !exists {
		fmt.Fprintf(stderr, "check-architecture: %s is missing.\n", *baselinePath)
		return 2
	}

	fresh, known, stale := compare(current, baseline)
	if *prune && len(stale) > 0 {
		if err := saveBaseline(*baselinePath, known); err != nil {
			fmt.Fprintln(stderr, "check-architecture:", err)
			return 2
		}
		fmt.Fprintf(stdout, "Removed %d fixed entries from %s.\n\n", len(stale), *baselinePath)
		stale = nil
	}

	missingQuotes, err := checkGuideQuotes(*guide)
	if err != nil {
		fmt.Fprintln(stderr, "check-architecture:", err)
		return 2
	}

	report(stdout, fresh, known, stale, missingQuotes, *listAll, *module)
	problems := failures(*root, fresh, stale, missingQuotes)
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		annotate(stdout, problems)
	}
	if *reportPath != "" {
		if err := writeReport(*reportPath, problems); err != nil {
			fmt.Fprintln(stderr, "check-architecture:", err)
			return 2
		}
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}

func report(w io.Writer, fresh, known, stale []Violation, missingQuotes []string, listAll bool, module string) {
	if len(fresh) > 0 {
		fmt.Fprintf(w, "%d new architecture violation(s). Fix them; the baseline does not accept new entries.\n\n", len(fresh))
		printGrouped(w, fresh)
	}
	if len(stale) > 0 {
		fmt.Fprintf(w, "%d baseline entries are fixed. Run `%s` from backend/ to remove them:\n", len(stale), pruneCommand)
		for _, v := range stale {
			fmt.Fprintf(w, "  %s  %s%s\n", v.Rule, v.Path, detailSuffix(v.Detail))
		}
		fmt.Fprintln(w)
	}
	if listAll {
		listed := known
		if module != "" {
			listed = nil
			prefix := internalDir + "/" + module + "/"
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

	if len(missingQuotes) > 0 {
		fmt.Fprintf(w, "The backend guardrails README no longer contains %d sentence(s) quoted in rules.go; update the quotes:\n", len(missingQuotes))
		for _, q := range missingQuotes {
			fmt.Fprintf(w, "  %s\n", q)
		}
		fmt.Fprintln(w)
	}

	if len(fresh) == 0 && len(stale) == 0 && len(missingQuotes) == 0 {
		fmt.Fprint(w, "Architecture check passed.")
	} else {
		fmt.Fprint(w, "Architecture check failed.")
	}
	fmt.Fprintf(w, " %s\n", baselineSummary(known))
	if !listAll && len(known) > 0 {
		fmt.Fprintln(w, "Add --all to list known violations, --module <name> to narrow.")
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
