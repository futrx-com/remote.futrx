package workspacefiles

import (
	"path/filepath"
	"strings"
)

// Contains reports whether p is root or inside it, comparing the paths
// lexically.
func Contains(p, root string) bool {
	relative, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
