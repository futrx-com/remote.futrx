package adapter

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// sampleOptions declares one option of every type.
func sampleOptions() OptionSet {
	low, high := 0.0, 100.0
	return OptionSet{
		{ID: StandardAutoCompaction, Label: "Auto-compact", Type: OptionBool, Default: json.RawMessage(`true`)},
		{ID: StandardCompactionThreshold, Label: "Compact at", Type: OptionNumber, Min: &low, Max: &high},
		{ID: "acme.profile", Label: "Profile", Type: OptionString},
		{ID: StandardSystemPrompt, Label: "System prompt", Type: OptionText, SessionBound: true},
		{ID: "acme.reasoning_summary", Label: "Reasoning summary", Type: OptionChoice, Choices: []Choice{
			{Value: "auto", Label: "Auto"}, {Value: "none", Label: "None"},
		}},
		{ID: StandardAllowedTools, Label: "Allowed tools", Type: OptionList},
	}
}

// TestOptionSetResolveFillsDefaultsAndTypes checks every type, a default, a
// null falling back to the default, and an option left without a value.
func TestOptionSetResolveFillsDefaultsAndTypes(t *testing.T) {
	options, err := sampleOptions().Resolve(OptionValues{
		StandardCompactionThreshold: json.RawMessage(`85`),
		"acme.profile":              json.RawMessage(`"fast"`),
		StandardSystemPrompt:        json.RawMessage(`"line one\nline two"`),
		"acme.reasoning_summary":    json.RawMessage(`"none"`),
		StandardAllowedTools:        json.RawMessage(`["Read","Edit"]`),
	})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if value, ok := options.Bool(StandardAutoCompaction); !ok || !value {
		t.Errorf("Bool(auto) = %v, %v; want the default true", value, ok)
	}
	if value, ok := options.Number(StandardCompactionThreshold); !ok || value != 85 {
		t.Errorf("Number(threshold) = %v, %v", value, ok)
	}
	if value, ok := options.String("acme.profile"); !ok || value != "fast" {
		t.Errorf("String(profile) = %q, %v", value, ok)
	}
	if value, ok := options.String(StandardSystemPrompt); !ok || value != "line one\nline two" {
		t.Errorf("String(system prompt) = %q, %v", value, ok)
	}
	if value, ok := options.String("acme.reasoning_summary"); !ok || value != "none" {
		t.Errorf("String(choice) = %q, %v", value, ok)
	}
	tools, ok := options.List(StandardAllowedTools)
	if !ok || !slices.Equal(tools, []string{"Read", "Edit"}) {
		t.Fatalf("List(tools) = %q, %v", tools, ok)
	}
	tools[0] = "Bash"
	if again, _ := options.List(StandardAllowedTools); again[0] != "Read" {
		t.Errorf("List returned the stored slice; a caller changed it to %q", again)
	}

	cleared, err := sampleOptions().Resolve(OptionValues{StandardAutoCompaction: json.RawMessage(`null`)})
	if err != nil {
		t.Fatalf("Resolve(null) = %v", err)
	}
	if value, ok := cleared.Bool(StandardAutoCompaction); !ok || !value {
		t.Errorf("Bool(auto) after null = %v, %v; want the default", value, ok)
	}
	if _, ok := cleared.Number(StandardCompactionThreshold); ok {
		t.Error("Number(threshold) has a value with no choice and no default")
	}
	if _, ok := (Options{}).String(StandardSystemPrompt); ok {
		t.Error("the zero Options has a value")
	}
}

// TestOptionSetResolveReportsEveryProblem checks that all bad values are
// named in one ErrInvalidOption.
func TestOptionSetResolveReportsEveryProblem(t *testing.T) {
	_, err := sampleOptions().Resolve(OptionValues{
		"acme.unknown":              json.RawMessage(`1`),
		StandardAutoCompaction:      json.RawMessage(`"yes"`),
		StandardCompactionThreshold: json.RawMessage(`120`),
		"acme.profile":              json.RawMessage(`"two\nlines"`),
		"acme.reasoning_summary":    json.RawMessage(`"detailed"`),
		StandardAllowedTools:        json.RawMessage(`"Read"`),
	})
	if !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("Resolve() = %v, want ErrInvalidOption", err)
	}
	for _, want := range []string{
		`unknown option "acme.unknown"`, "want true or false", "120 is out of range",
		"want one line", `"detailed" is not a choice`, "want a list of strings",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

// TestManifestValidateChecksOptionDeclarations checks the rules for
// declaring options.
func TestManifestValidateChecksOptionDeclarations(t *testing.T) {
	low, high := 10.0, 1.0
	cases := map[string]struct {
		option Option
		want   string
	}{
		"standard of wrong type": {Option{ID: StandardSystemPrompt, Label: "Prompt", Type: OptionString}, `standard option "instructions.system_prompt" must be text`},
		"no namespace":           {Option{ID: "verbose", Label: "Verbose", Type: OptionBool}, `"acme." followed by a lowercase name`},
		"other namespace":        {Option{ID: "other.verbose", Label: "Verbose", Type: OptionBool}, `"acme." followed by a lowercase name`},
		"uppercase name":         {Option{ID: "acme.Verbose", Label: "Verbose", Type: OptionBool}, `"acme." followed by a lowercase name`},
		"no label":               {Option{ID: "acme.verbose", Type: OptionBool}, "needs a Label"},
		"unknown type":           {Option{ID: "acme.verbose", Label: "Verbose", Type: "color"}, `unknown type "color"`},
		"choice without choices": {Option{ID: "acme.mode", Label: "Mode", Type: OptionChoice}, "only a choice option has Choices"},
		"choices on a bool": {Option{ID: "acme.mode", Label: "Mode", Type: OptionBool, Choices: []Choice{{Value: "a"}}},
			"only a choice option has Choices"},
		"repeated choice": {Option{ID: "acme.mode", Label: "Mode", Type: OptionChoice, Choices: []Choice{{Value: "a"}, {Value: "a"}}},
			`empty or repeated choice "a"`},
		"bounds on a bool": {Option{ID: "acme.verbose", Label: "Verbose", Type: OptionBool, Min: &low}, "only a number option has Min or Max"},
		"min above max":    {Option{ID: "acme.size", Label: "Size", Type: OptionNumber, Min: &low, Max: &high}, "Min above Max"},
		"bad default":      {Option{ID: "acme.verbose", Label: "Verbose", Type: OptionBool, Default: json.RawMessage(`"yes"`)}, "default: want true or false"},
	}
	for name, tc := range cases {
		manifest := deviceCodeManifest()
		manifest.Options = OptionSet{tc.option}
		err := manifest.Validate()
		if !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}

	duplicate := deviceCodeManifest()
	duplicate.Options = OptionSet{
		{ID: "acme.verbose", Label: "Verbose", Type: OptionBool},
		{ID: "acme.verbose", Label: "Verbose again", Type: OptionBool},
	}
	if err := duplicate.Validate(); err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Errorf("duplicate option: Validate() = %v", err)
	}

	valid := deviceCodeManifest()
	valid.Options = sampleOptions()
	if err := valid.Validate(); err != nil {
		t.Errorf("sample options: Validate() = %v", err)
	}
}

// TestSecretOptionsKeepTheValueOut checks that a secret option resolves to
// the variable that will hold it, and that a value passed where the secret
// store belongs is refused without being echoed.
func TestSecretOptionsKeepTheValueOut(t *testing.T) {
	set := OptionSet{{ID: "acme.github_token", Label: "GitHub token", Type: OptionSecret, EnvVar: "GITHUB_TOKEN"}}
	options, err := set.Resolve(OptionValues{"acme.github_token": json.RawMessage(`true`)})
	if err != nil {
		t.Fatalf("Resolve(true) = %v", err)
	}
	if name, ok := options.Secret("acme.github_token"); !ok || name != "GITHUB_TOKEN" {
		t.Fatalf("Secret() = %q, %v; want GITHUB_TOKEN", name, ok)
	}
	if _, ok := options.String("acme.github_token"); ok {
		t.Fatal("String() returned a secret option")
	}
	unset, err := set.Resolve(nil)
	if err != nil {
		t.Fatalf("Resolve(nil) = %v", err)
	}
	if _, ok := unset.Secret("acme.github_token"); ok {
		t.Fatal("Secret() reports a secret that is not stored")
	}
	for _, raw := range []string{`"ghp_secretvalue"`, `false`, `1`} {
		_, err := set.Resolve(OptionValues{"acme.github_token": json.RawMessage(raw)})
		if !errors.Is(err, ErrInvalidOption) || strings.Contains(err.Error(), "ghp_secretvalue") {
			t.Errorf("Resolve(%s) = %v, want ErrInvalidOption without the value", raw, err)
		}
	}
}

// TestManifestValidateChecksSecretOptions checks the rules for declaring a
// secret option and the variable it arrives in.
func TestManifestValidateChecksSecretOptions(t *testing.T) {
	secret := func(id, envVar string) Option {
		return Option{ID: id, Label: "Token", Type: OptionSecret, EnvVar: envVar}
	}
	cases := map[string]struct {
		options OptionSet
		want    string
	}{
		"no variable":         {OptionSet{secret("acme.token", "")}, "needs an EnvVar"},
		"default":             {OptionSet{{ID: "acme.token", Label: "Token", Type: OptionSecret, EnvVar: "TOKEN", Default: json.RawMessage(`true`)}}, "has no default"},
		"variable on a bool":  {OptionSet{{ID: "acme.verbose", Label: "Verbose", Type: OptionBool, EnvVar: "VERBOSE"}}, "only a secret option has an EnvVar"},
		"home variable":       {OptionSet{secret("acme.token", "ACME_HOME")}, "already set by the platform or another option"},
		"stripped variable":   {OptionSet{secret("acme.token", "ACME_API_KEY")}, "already set by the platform or another option"},
		"HOME":                {OptionSet{secret("acme.token", "HOME")}, "already set by the platform or another option"},
		"two secrets one var": {OptionSet{secret("acme.token", "TOKEN"), secret("acme.other_token", "TOKEN")}, "already set by the platform or another option"},
	}
	for name, tc := range cases {
		manifest := deviceCodeManifest()
		manifest.Options = tc.options
		err := manifest.Validate()
		if !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}
}
