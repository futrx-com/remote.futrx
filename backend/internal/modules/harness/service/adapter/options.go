package adapter

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// OptionSet is every control a harness exposes over its CLI: system
// prompts, compaction, limits, tools, credentials, or any flag, config key,
// or variable the CLI reads. The platform shows them, stores the values users
// choose (an OptionSecret's in its secret store), checks them with Resolve,
// and hands the result to Launch and NewProtocol, which turn it into the
// CLI's own arguments, configuration, or protocol fields.
type OptionSet []Option

// Option is one control. Its ID is a Standard* ID when the control means
// the same on every CLI, or "<harness ID>.<name>" for anything else.
type Option struct {
	// Global allows administrators to set this control for all accounts.
	Global bool
	// Pattern optionally restricts single-line strings, such as model aliases.
	Pattern     string
	ID          string
	Label       string
	Description string
	Type        OptionType
	// Choices are the values of an OptionChoice.
	Choices []Choice
	// Min and Max bound an OptionNumber; nil leaves that side open.
	Min *float64
	Max *float64
	// Default is the value used when none is chosen, as JSON. Empty leaves
	// the CLI's own default, and the adapter passes nothing. An OptionSecret
	// has none.
	Default json.RawMessage
	// EnvVar is the variable the platform puts an OptionSecret's value in
	// for every run, such as "GITHUB_TOKEN". Only an OptionSecret has one.
	EnvVar string
	// SessionBound means a change takes effect only in a new native
	// session, as with a system prompt fixed when the session starts.
	SessionBound bool
}

// OptionType names the kind of value an Option holds, such as OptionText.
type OptionType string

// Choice is one value of an OptionChoice, with its label.
type Choice struct {
	Value string
	Label string
}

// OptionValues are values chosen for options, by option ID, as JSON, the way
// the UI and storage carry them. A JSON null means no choice. An
// OptionSecret's value is never here: the platform passes true when its
// secret store holds one.
type OptionValues map[string]json.RawMessage

// Options are option values checked against an OptionSet, with defaults
// filled in. Its getters report false for an option with no value, so the
// adapter can leave the CLI's own default in place. The zero Options has no
// values.
type Options struct {
	values map[string]any
}

// secretValue is a resolved OptionSecret: the variable that will hold it.
type secretValue struct {
	envVar string
}

// customOptionName is the shape of the part of a custom option ID after the
// harness ID and its dot.
var customOptionName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

// Resolve checks values against s and returns them with defaults filled in.
// It returns ErrInvalidOption listing every unknown option and every value
// of the wrong type, out of range, or not among the choices.
func (s OptionSet) Resolve(values OptionValues) (Options, error) {
	resolved := Options{values: map[string]any{}}
	var problems []string
	for id := range values {
		if !slices.ContainsFunc(s, func(option Option) bool { return option.ID == id }) {
			problems = append(problems, fmt.Sprintf("unknown option %q", id))
		}
	}
	for _, option := range s {
		raw, chosen := values[option.ID]
		if !chosen || isNull(raw) {
			raw = option.Default
		}
		if len(raw) == 0 {
			continue
		}
		value, err := option.decode(raw)
		if err != nil {
			problems = append(problems, fmt.Sprintf("option %q: %v", option.ID, err))
			continue
		}
		resolved.values[option.ID] = value
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return Options{}, fmt.Errorf("%w: %s", ErrInvalidOption, strings.Join(problems, "; "))
	}
	return resolved, nil
}

// problems returns the rules s breaks for the harness harnessID: duplicate
// IDs, IDs that are neither standard nor "<harnessID>.<name>", a standard
// option of the wrong type, a secret's variable that the platform already
// sets (reserved) or another secret uses, and each option's own problems.
func (s OptionSet) problems(harnessID string, reserved map[string]bool) []string {
	var problems []string
	seen := map[string]bool{}
	variables := map[string]bool{}
	for _, option := range s {
		if seen[option.ID] {
			problems = append(problems, fmt.Sprintf("option %q is declared twice", option.ID))
		}
		seen[option.ID] = true
		if option.EnvVar != "" && (reserved[option.EnvVar] || variables[option.EnvVar]) {
			problems = append(problems, fmt.Sprintf("option %q: EnvVar %s is already set by the platform or another option", option.ID, option.EnvVar))
		}
		variables[option.EnvVar] = true
		if standard, ok := standardOptionType(option.ID); ok {
			if option.Type != standard {
				problems = append(problems, fmt.Sprintf("standard option %q must be %s", option.ID, standard))
			}
		} else if name, ok := strings.CutPrefix(option.ID, harnessID+"."); !ok || !customOptionName.MatchString(name) {
			problems = append(problems, fmt.Sprintf("option %q must be a standard ID or %q followed by a lowercase name", option.ID, harnessID+"."))
		}
		problems = append(problems, option.problems()...)
	}
	return problems
}

// secretEnvironment returns the variables the secrets of s arrive in.
func (s OptionSet) secretEnvironment() []string {
	var names []string
	for _, option := range s {
		if option.Type == OptionSecret && option.EnvVar != "" {
			names = append(names, option.EnvVar)
		}
	}
	return names
}

// Bool returns the value of the OptionBool id, and whether it has one.
func (o Options) Bool(id string) (bool, bool) {
	value, ok := o.values[id].(bool)
	return value, ok
}

// Number returns the value of the OptionNumber id, and whether it has one.
func (o Options) Number(id string) (float64, bool) {
	value, ok := o.values[id].(float64)
	return value, ok
}

// String returns the value of the OptionString, OptionText, or OptionChoice
// id, and whether it has one.
func (o Options) String(id string) (string, bool) {
	value, ok := o.values[id].(string)
	return value, ok
}

// List returns a copy of the value of the OptionList id, and whether it has
// one.
func (o Options) List(id string) ([]string, bool) {
	value, ok := o.values[id].([]string)
	return slices.Clone(value), ok
}

// Secret returns the variable that holds the OptionSecret id's value for the
// run, and whether a secret is stored. The value itself never reaches the
// adapter: point the CLI at the variable, such as with a flag or a config
// key that names it.
func (o Options) Secret(id string) (string, bool) {
	value, ok := o.values[id].(secretValue)
	return value.envVar, ok
}

// problems returns what o lacks: a label, a known type, choices only and
// always for OptionChoice with unique non-empty values, bounds only for
// OptionNumber and in order, an EnvVar and no default exactly for
// OptionSecret, and a default that fits.
func (o Option) problems() []string {
	var problems []string
	if strings.TrimSpace(o.Label) == "" {
		problems = append(problems, fmt.Sprintf("option %q needs a Label", o.ID))
	}
	if !o.Type.valid() {
		problems = append(problems, fmt.Sprintf("option %q has unknown type %q", o.ID, o.Type))
	}
	values := map[string]bool{}
	for _, choice := range o.Choices {
		if choice.Value == "" || values[choice.Value] {
			problems = append(problems, fmt.Sprintf("option %q has an empty or repeated choice %q", o.ID, choice.Value))
		}
		values[choice.Value] = true
	}
	if (o.Type == OptionChoice) != (len(o.Choices) > 0) {
		problems = append(problems, fmt.Sprintf("option %q: only a choice option has Choices, and it needs some", o.ID))
	}
	if (o.Min != nil || o.Max != nil) && o.Type != OptionNumber {
		problems = append(problems, fmt.Sprintf("option %q: only a number option has Min or Max", o.ID))
	}
	if o.Min != nil && o.Max != nil && *o.Min > *o.Max {
		problems = append(problems, fmt.Sprintf("option %q has Min above Max", o.ID))
	}
	if o.Pattern != "" {
		if _, err := regexp.Compile(o.Pattern); err != nil || o.Type != OptionString {
			problems = append(problems, fmt.Sprintf("option %q needs a valid string pattern", o.ID))
		}
	}
	if o.Type == OptionSecret {
		if !environmentNamePattern.MatchString(o.EnvVar) {
			problems = append(problems, fmt.Sprintf("secret option %q needs an EnvVar", o.ID))
		}
		if len(o.Default) > 0 {
			problems = append(problems, fmt.Sprintf("secret option %q has no default", o.ID))
		}
	} else if o.EnvVar != "" {
		problems = append(problems, fmt.Sprintf("option %q: only a secret option has an EnvVar", o.ID))
	}
	if len(o.Default) > 0 && o.Type.valid() && o.Type != OptionSecret {
		if _, err := o.decode(o.Default); err != nil {
			problems = append(problems, fmt.Sprintf("option %q default: %v", o.ID, err))
		}
	}
	return problems
}

// decode returns raw as o's type: a bool, a finite float64 within bounds, a
// string (one line for OptionString, among the choices for OptionChoice), a
// []string, or for OptionSecret, given true, the variable that will hold it.
func (o Option) decode(raw json.RawMessage) (any, error) {
	switch o.Type {
	case OptionBool:
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("want true or false")
		}
		return value, nil
	case OptionNumber:
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, fmt.Errorf("want a number")
		}
		if (o.Min != nil && value < *o.Min) || (o.Max != nil && value > *o.Max) {
			return nil, fmt.Errorf("%v is out of range", value)
		}
		return value, nil
	case OptionString, OptionText, OptionChoice:
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("want a string")
		}
		if o.Type == OptionString && strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("want one line")
		}
		if o.Pattern != "" {
			if matches, err := regexp.MatchString(o.Pattern, value); err != nil || !matches {
				return nil, fmt.Errorf("invalid format")
			}
		}
		if o.Type == OptionChoice && !slices.ContainsFunc(o.Choices, func(choice Choice) bool { return choice.Value == value }) {
			return nil, fmt.Errorf("%q is not a choice", value)
		}
		return value, nil
	case OptionList:
		var value []string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("want a list of strings")
		}
		return value, nil
	case OptionSecret:
		var stored bool
		if err := json.Unmarshal(raw, &stored); err != nil || !stored {
			return nil, fmt.Errorf("a secret's value belongs in the secret store; pass true when one is stored")
		}
		return secretValue{envVar: o.EnvVar}, nil
	default:
		return nil, fmt.Errorf("unknown type %q", o.Type)
	}
}

// valid reports whether t is a known option type.
func (t OptionType) valid() bool {
	switch t {
	case OptionBool, OptionNumber, OptionString, OptionText, OptionChoice, OptionList, OptionSecret:
		return true
	default:
		return false
	}
}

// standardOptionType returns the type a standard option ID must have, and
// whether id is standard.
func standardOptionType(id string) (OptionType, bool) {
	switch id {
	case StandardSystemPrompt, StandardAppendSystemPrompt:
		return OptionText, true
	case StandardWebSearch:
		return OptionBool, true
	case StandardMaxTurns, StandardMaxBudgetUSD:
		return OptionNumber, true
	case StandardAllowedTools, StandardDeniedTools:
		return OptionList, true
	default:
		return "", false
	}
}

// isNull reports whether raw is the JSON null.
func isNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
