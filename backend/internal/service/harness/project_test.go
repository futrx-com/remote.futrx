package harness

import (
	"context"
	"testing"
)

func TestRunProjectRequiresPreparationOnlyForProjectRuns(t *testing.T) {
	host, err := ResolveRunProject(context.Background(), nil, RunRequest{}, nil, nil)
	if err != nil || host != nil {
		t.Fatalf("host run = %v, %v", host, err)
	}
	if _, err := ResolveRunProject(context.Background(), nil, RunRequest{ProjectID: "project"}, nil, nil); err == nil {
		t.Fatal("project run accepted without a preparer")
	}
}
