package tests

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// adapterSampleOptions declares one option of every type.
func adapterSampleOptions() adapter.OptionSet {
	low, high := 0.0, 100.0
	return adapter.OptionSet{
		{ID: adapter.StandardAutoCompaction, Label: "Auto-compact", Type: adapter.OptionBool, Default: json.RawMessage(`true`)},
		{ID: adapter.StandardCompactionThreshold, Label: "Compact at", Type: adapter.OptionNumber, Min: &low, Max: &high},
		{ID: "acme.profile", Label: "Profile", Type: adapter.OptionString},
		{ID: adapter.StandardSystemPrompt, Label: "System prompt", Type: adapter.OptionText, SessionBound: true},
		{ID: "acme.reasoning_summary", Label: "Reasoning summary", Type: adapter.OptionChoice, Choices: []adapter.Choice{
			{Value: "auto", Label: "Auto"}, {Value: "none", Label: "None"},
		}},
		{ID: adapter.StandardAllowedTools, Label: "Allowed tools", Type: adapter.OptionList},
	}
}

// TestAdapterOptionSetResolveFillsDefaultsAndTypes checks every type, a default, a
// null falling back to the default, and an option left without a value.
func TestAdapterOptionSetResolveFillsDefaultsAndTypes(t *testing.T) {
	options, err := adapterSampleOptions().Resolve(adapter.OptionValues{
		adapter.StandardCompactionThreshold: json.RawMessage(`85`),
		"acme.profile":                      json.RawMessage(`"fast"`),
		adapter.StandardSystemPrompt:        json.RawMessage(`"line one\nline two"`),
		"acme.reasoning_summary":            json.RawMessage(`"none"`),
		adapter.StandardAllowedTools:        json.RawMessage(`["Read","Edit"]`),
	})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if value, ok := options.Bool(adapter.StandardAutoCompaction); !ok || !value {
		t.Errorf("Bool(auto) = %v, %v; want the default true", value, ok)
	}
	if value, ok := options.Number(adapter.StandardCompactionThreshold); !ok || value != 85 {
		t.Errorf("Number(threshold) = %v, %v", value, ok)
	}
	if value, ok := options.String("acme.profile"); !ok || value != "fast" {
		t.Errorf("String(profile) = %q, %v", value, ok)
	}
	if value, ok := options.String(adapter.StandardSystemPrompt); !ok || value != "line one\nline two" {
		t.Errorf("String(system prompt) = %q, %v", value, ok)
	}
	if value, ok := options.String("acme.reasoning_summary"); !ok || value != "none" {
		t.Errorf("String(choice) = %q, %v", value, ok)
	}
	tools, ok := options.List(adapter.StandardAllowedTools)
	if !ok || !slices.Equal(tools, []string{"Read", "Edit"}) {
		t.Fatalf("List(tools) = %q, %v", tools, ok)
	}
	tools[0] = "Bash"
	if again, _ := options.List(adapter.StandardAllowedTools); again[0] != "Read" {
		t.Errorf("List returned the stored slice; a caller changed it to %q", again)
	}

	cleared, err := adapterSampleOptions().Resolve(adapter.OptionValues{adapter.StandardAutoCompaction: json.RawMessage(`null`)})
	if err != nil {
		t.Fatalf("Resolve(null) = %v", err)
	}
	if value, ok := cleared.Bool(adapter.StandardAutoCompaction); !ok || !value {
		t.Errorf("Bool(auto) after null = %v, %v; want the default", value, ok)
	}
	if _, ok := cleared.Number(adapter.StandardCompactionThreshold); ok {
		t.Error("Number(threshold) has a value with no choice and no default")
	}
	if _, ok := (adapter.Options{}).String(adapter.StandardSystemPrompt); ok {
		t.Error("the zero Options has a value")
	}
}

// TestAdapterOptionSetResolveReportsEveryProblem checks that all bad values are
// named in one ErrInvalidOption.
func TestAdapterOptionSetResolveReportsEveryProblem(t *testing.T) {
	_, err := adapterSampleOptions().Resolve(adapter.OptionValues{
		"acme.unknown":                      json.RawMessage(`1`),
		adapter.StandardAutoCompaction:      json.RawMessage(`"yes"`),
		adapter.StandardCompactionThreshold: json.RawMessage(`120`),
		"acme.profile":                      json.RawMessage(`"two\nlines"`),
		"acme.reasoning_summary":            json.RawMessage(`"detailed"`),
		adapter.StandardAllowedTools:        json.RawMessage(`"Read"`),
	})
	if !errors.Is(err, adapter.ErrInvalidOption) {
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

// TestAdapterManifestValidateChecksOptionDeclarations checks the rules for
// declaring options.
func TestAdapterManifestValidateChecksOptionDeclarations(t *testing.T) {
	low, high := 10.0, 1.0
	cases := map[string]struct {
		option adapter.Option
		want   string
	}{
		"standard of wrong type": {adapter.Option{ID: adapter.StandardSystemPrompt, Label: "Prompt", Type: adapter.OptionString}, `standard option "instructions.system_prompt" must be text`},
		"no namespace":           {adapter.Option{ID: "verbose", Label: "Verbose", Type: adapter.OptionBool}, `"acme." followed by a lowercase name`},
		"other namespace":        {adapter.Option{ID: "other.verbose", Label: "Verbose", Type: adapter.OptionBool}, `"acme." followed by a lowercase name`},
		"uppercase name":         {adapter.Option{ID: "acme.Verbose", Label: "Verbose", Type: adapter.OptionBool}, `"acme." followed by a lowercase name`},
		"no label":               {adapter.Option{ID: "acme.verbose", Type: adapter.OptionBool}, "needs a Label"},
		"unknown type":           {adapter.Option{ID: "acme.verbose", Label: "Verbose", Type: "color"}, `unknown type "color"`},
		"choice without choices": {adapter.Option{ID: "acme.mode", Label: "Mode", Type: adapter.OptionChoice}, "only a choice option has Choices"},
		"choices on a bool": {adapter.Option{ID: "acme.mode", Label: "Mode", Type: adapter.OptionBool, Choices: []adapter.Choice{{Value: "a"}}},
			"only a choice option has Choices"},
		"repeated choice": {adapter.Option{ID: "acme.mode", Label: "Mode", Type: adapter.OptionChoice, Choices: []adapter.Choice{{Value: "a"}, {Value: "a"}}},
			`empty or repeated choice "a"`},
		"bounds on a bool": {adapter.Option{ID: "acme.verbose", Label: "Verbose", Type: adapter.OptionBool, Min: &low}, "only a number option has Min or Max"},
		"min above max":    {adapter.Option{ID: "acme.size", Label: "Size", Type: adapter.OptionNumber, Min: &low, Max: &high}, "Min above Max"},
		"bad default":      {adapter.Option{ID: "acme.verbose", Label: "Verbose", Type: adapter.OptionBool, Default: json.RawMessage(`"yes"`)}, "default: want true or false"},
	}
	for name, tc := range cases {
		manifest := adapterDeviceCodeManifest()
		manifest.Options = adapter.OptionSet{tc.option}
		err := manifest.Validate()
		if !errors.Is(err, adapter.ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}

	duplicate := adapterDeviceCodeManifest()
	duplicate.Options = adapter.OptionSet{
		{ID: "acme.verbose", Label: "Verbose", Type: adapter.OptionBool},
		{ID: "acme.verbose", Label: "Verbose again", Type: adapter.OptionBool},
	}
	if err := duplicate.Validate(); err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Errorf("duplicate option: Validate() = %v", err)
	}

	valid := adapterDeviceCodeManifest()
	valid.Options = adapterSampleOptions()
	if err := valid.Validate(); err != nil {
		t.Errorf("sample options: Validate() = %v", err)
	}
}

// TestAdapterSecretOptionsKeepTheValueOut checks that a secret option resolves to
// the variable that will hold it, and that a value passed where the secret
// store belongs is refused without being echoed.
func TestAdapterSecretOptionsKeepTheValueOut(t *testing.T) {
	set := adapter.OptionSet{{ID: "acme.github_token", Label: "GitHub token", Type: adapter.OptionSecret, EnvVar: "GITHUB_TOKEN"}}
	options, err := set.Resolve(adapter.OptionValues{"acme.github_token": json.RawMessage(`true`)})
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
		_, err := set.Resolve(adapter.OptionValues{"acme.github_token": json.RawMessage(raw)})
		if !errors.Is(err, adapter.ErrInvalidOption) || strings.Contains(err.Error(), "ghp_secretvalue") {
			t.Errorf("Resolve(%s) = %v, want ErrInvalidOption without the value", raw, err)
		}
	}
}

// TestAdapterManifestValidateChecksSecretOptions checks the rules for declaring a
// secret option and the variable it arrives in.
func TestAdapterManifestValidateChecksSecretOptions(t *testing.T) {
	secret := func(id, envVar string) adapter.Option {
		return adapter.Option{ID: id, Label: "Token", Type: adapter.OptionSecret, EnvVar: envVar}
	}
	cases := map[string]struct {
		options adapter.OptionSet
		want    string
	}{
		"no variable":         {adapter.OptionSet{secret("acme.token", "")}, "needs an EnvVar"},
		"default":             {adapter.OptionSet{{ID: "acme.token", Label: "Token", Type: adapter.OptionSecret, EnvVar: "TOKEN", Default: json.RawMessage(`true`)}}, "has no default"},
		"variable on a bool":  {adapter.OptionSet{{ID: "acme.verbose", Label: "Verbose", Type: adapter.OptionBool, EnvVar: "VERBOSE"}}, "only a secret option has an EnvVar"},
		"home variable":       {adapter.OptionSet{secret("acme.token", "ACME_HOME")}, "already set by the platform or another option"},
		"stripped variable":   {adapter.OptionSet{secret("acme.token", "ACME_API_KEY")}, "already set by the platform or another option"},
		"HOME":                {adapter.OptionSet{secret("acme.token", "HOME")}, "already set by the platform or another option"},
		"two secrets one var": {adapter.OptionSet{secret("acme.token", "TOKEN"), secret("acme.other_token", "TOKEN")}, "already set by the platform or another option"},
	}
	for name, tc := range cases {
		manifest := adapterDeviceCodeManifest()
		manifest.Options = tc.options
		err := manifest.Validate()
		if !errors.Is(err, adapter.ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}
}
