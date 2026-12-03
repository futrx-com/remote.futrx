package workspace

import "testing"

func TestHarnessInstructions(t *testing.T) {
	const instructions = "shared instructions"
	provisioner := NewProvisioner(nil, nil, nil, []byte(instructions))
	if got := provisioner.HarnessInstructions(); got != instructions {
		t.Fatalf("instructions = %q, want %q", got, instructions)
	}
}
