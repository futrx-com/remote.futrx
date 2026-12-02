package runtime

import (
	"reflect"
	"strings"
	"testing"
)

func TestDrainStderrContinuesAfterLongLine(t *testing.T) {
	input := strings.Repeat("x", 64<<10) + "\nnext\r\nlast"
	var lines []string
	DrainStderr(strings.NewReader(input), 5, func(line string) { lines = append(lines, line) })
	if !reflect.DeepEqual(lines, []string{"xxxxx", "next", "last"}) {
		t.Fatalf("lines = %q", lines)
	}
	if got := CaptureStderr(strings.NewReader(input), "test", "", 5, 3); got != "xxx" {
		t.Fatalf("capture = %q", got)
	}
}
