package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/fstest"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
)

func TestCatalogSelectsAndOrdersCrossedReleases(t *testing.T) {
	files := fstest.MapFS{}
	for release, id := range map[string]string{
		"1.2.0": "first", "1.10.0": "second", "2.0.0": "future",
	} {
		dir := "releases/" + release + "/"
		files[dir+"meta.json"] = &fstest.MapFile{Data: []byte(`{"id":"` + id + `"}`)}
		files[dir+"migrate.sh"] = &fstest.MapFile{Data: []byte(id)}
	}
	target, _ := coreversion.ParseRelease("v1.10.1")
	got, err := catalog(files, target)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].id != "first" || got[1].id != "second" {
		t.Fatalf("migrations = %+v", got)
	}
}

type migrationContainer struct {
	corelxd.Runner
	fail  bool
	state string
	calls []string
	power []string
}

func (c *migrationContainer) Run(_ context.Context, args ...string) (string, error) {
	switch args[0] {
	case "list":
		return c.state + "\n", nil
	case "start", "stop":
		c.power = append(c.power, args[0])
		return "", nil
	}
	return "", errors.New("unexpected container command")
}

func (c *migrationContainer) RunStdin(_ context.Context, script io.Reader, args ...string) (string, error) {
	want := []string{"exec", "project", "--", "env", "HOME=/root", "sh", "-eu", "-s"}
	if !slices.Equal(args, want) {
		return "", errors.New("unexpected container command")
	}
	data, err := io.ReadAll(script)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("empty migration script")
	}
	c.calls = append(c.calls, string(data))
	if c.fail {
		return "script failure", errors.New("exit 1")
	}
	return "", nil
}

func TestApplyPersistsPerProjectSuccessAndRetriesErrors(t *testing.T) {
	dir := t.TempDir()
	container := &migrationContainer{fail: true}
	apply := func(id, created string) error {
		t.Helper()
		runner, err := newRunner(container, "v0.41.0", dir)
		if err != nil {
			t.Fatal(err)
		}
		return runner.Apply(context.Background(), id, "project", created)
	}
	if err := apply("aa01", ""); err == nil {
		t.Fatal("failed script reported success")
	}
	container.fail = false
	for _, input := range []struct{ id, created string }{
		{"aa01", ""}, {"aa01", ""}, {"aa02", "0.39.0"}, {"aa03", "0.40.0"}, {"aa04", "0.42.0"},
	} {
		if err := apply(input.id, input.created); err != nil {
			t.Fatal(err)
		}
	}
	if len(container.calls) != 3 {
		t.Fatalf("got %d script calls, want 3", len(container.calls))
	}
	if err := apply("../aa01", ""); err == nil {
		t.Fatal("accepted invalid project ID")
	}
}

func TestApplyStartsAStoppedContainerOnlyForPendingScripts(t *testing.T) {
	dir := t.TempDir()
	container := &migrationContainer{state: "STOPPED"}
	for range 2 {
		runner, err := newRunner(container, "0.42.0", dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Apply(context.Background(), "aa01", "project", ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(container.calls) != 2 || !slices.Equal(container.power, []string{"start", "stop"}) {
		t.Fatalf("%d scripts, power changes %v", len(container.calls), container.power)
	}
	container.state, container.power = "RUNNING", nil
	runner, err := newRunner(container, "0.42.0", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Apply(context.Background(), "aa02", "project", ""); err != nil || len(container.power) != 0 {
		t.Fatalf("running container: %v, power changes %v", err, container.power)
	}
}
