package apt

import "testing"

func TestFilterSourcesListKeepsEverythingButCaddy(t *testing.T) {
	in := "# deb https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main\n" +
		"deb [arch=amd64 signed-by=/caddy.gpg] https://dl.cloudsmith.io/public/caddy/stable/deb/debian/ any-version main\n" +
		"deb https://dl.cloudsmith.io/public/caddy/testing/deb/debian any-version main\n"
	want := "# deb https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main\n" +
		"deb https://dl.cloudsmith.io/public/caddy/testing/deb/debian any-version main\n"
	got, removed, err := filterSources(in, listFormat)
	if err != nil || !removed || got != want {
		t.Fatalf("filterSources = %q, %v, %v; want %q", got, removed, err, want)
	}
}

func TestFilterDeb822DropsAStanzaLeftWithoutURIs(t *testing.T) {
	in := "Types: deb\nURIs: https://dl.cloudsmith.io/public/caddy/stable/deb/debian\nSuites: any-version\n\n" +
		"Types: deb\nuris: https://archive.ubuntu.com/ubuntu\nSuites: noble\n"
	want := "Types: deb\nuris: https://archive.ubuntu.com/ubuntu\nSuites: noble\n\n"
	got, removed, err := filterSources(in, deb822Format)
	if err != nil || !removed || got != want {
		t.Fatalf("filterSources = %q, %v, %v; want %q", got, removed, err, want)
	}
}

func TestFilterSourcesWithoutCaddyRemovesNothing(t *testing.T) {
	in := "deb https://archive.ubuntu.com/ubuntu noble main\n"
	got, removed, err := filterSources(in, listFormat)
	if err != nil || removed || got != in {
		t.Fatalf("filterSources = %q, %v, %v", got, removed, err)
	}
	if _, _, err := filterSources(in, "conf"); err == nil {
		t.Fatal("an unknown source format was accepted")
	}
}

func TestParseShellAssignments(t *testing.T) {
	got := parseShellAssignments(`source_list='/etc/apt/sources.list'` + "\n" + `source_parts="/etc/apt/my \"parts\"/"` + "\n" + `other=a\ b` + "\n")
	for name, want := range map[string]string{
		"source_list":  "/etc/apt/sources.list",
		"source_parts": `/etc/apt/my "parts"/`,
		"other":        "a b",
	} {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
}
