package harness

import (
	"context"
	"testing"
)

type preparerWithoutInstructions struct{}

func (preparerWithoutInstructions) Prepare(context.Context, ProjectPreparationRequest, func(Event)) (PreparedProject, error) {
	return PreparedProject{}, nil
}

type preparerWithInstructions struct{ preparerWithoutInstructions }

func (preparerWithInstructions) Instructions() string { return "shared" }

func TestProjectInstructionsOnlyForProjectRunsWithASource(t *testing.T) {
	tests := []struct {
		name      string
		preparer  ProjectPreparer
		projectID string
		slug      string
		want      string
	}{
		{"project run", preparerWithInstructions{}, "p1", "demo-2", "shared\nProject slug: demo-2"},
		{"legacy project without slug", preparerWithInstructions{}, "p1", "", "shared"},
		{"host run", preparerWithInstructions{}, "", "demo-2", ""},
		{"no preparer", nil, "p1", "demo-2", ""},
		{"preparer without instructions", preparerWithoutInstructions{}, "p1", "demo-2", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ProjectInstructions(test.preparer, test.projectID, test.slug); got != test.want {
				t.Fatalf("ProjectInstructions = %q, want %q", got, test.want)
			}
		})
	}
}
