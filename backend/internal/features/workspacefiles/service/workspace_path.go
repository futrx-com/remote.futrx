package service

import (
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
)

// Target is a file a chat named, resolved inside the chat's workspace: its
// host path, the workspace root, and the line and column the reference
// pointed at (zero when it named none).
type Target struct {
	FilePath      string
	WorkspaceRoot string
	Line          int
	Column        int
}

// WorkspaceRoot returns the workspace root of a chat working in cwd: the
// nearest enclosing folder named workspace, or cwd itself when there is none.
// It returns "" when cwd is not absolute.
func WorkspaceRoot(cwd string) string {
	cwd = filepath.Clean(strings.TrimSpace(cwd))
	if !filepath.IsAbs(cwd) {
		return ""
	}
	if cwd == workspacefiles.ContainerWorkspace {
		return cwd
	}
	marker := string(filepath.Separator) + workspacefiles.WorkspaceDirName
	if strings.HasSuffix(cwd, marker) {
		return cwd
	}
	needle := marker + string(filepath.Separator)
	if index := strings.Index(cwd, needle); index >= 0 {
		return cwd[:index+len(marker)]
	}
	return cwd
}

// Contains reports whether p is root or inside it, comparing the paths
// lexically.
func Contains(p, root string) bool {
	relative, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

// ResolveFile maps rawPath, as a chat working in cwd names it, to a file in
// the chat's workspace. rawPath is a container path under /workspace, which
// maps onto the workspace root, or an absolute host path inside the
// workspace. A ":line", ":line:column", or "#Lline" suffix is split off, and
// a query string is dropped.
func ResolveFile(rawPath, cwd string) (Target, error) {
	workspaceRoot := WorkspaceRoot(cwd)
	if workspaceRoot == "" {
		return Target{}, workspacefiles.ErrWorkspaceUnavailable
	}

	rawPath, line, column := parseLineReference(rawPath)
	if rawPath == "" {
		return Target{}, workspacefiles.ErrPathRequired
	}

	cleaned := filepath.Clean(rawPath)
	if isContainerPath(cleaned) {
		relative := strings.TrimPrefix(cleaned, workspacefiles.ContainerWorkspace)
		filePath := filepath.Join(workspaceRoot, strings.TrimPrefix(relative, "/"))
		if !Contains(filePath, workspaceRoot) {
			return Target{}, workspacefiles.ErrPathEscapesWorkspace
		}
		return Target{FilePath: filePath, WorkspaceRoot: workspaceRoot, Line: line, Column: column}, nil
	}

	if !filepath.IsAbs(cleaned) {
		return Target{}, workspacefiles.ErrPathNotAbsolute
	}
	if !Contains(cleaned, workspaceRoot) {
		return Target{}, workspacefiles.ErrPathOutsideWorkspace
	}
	return Target{FilePath: cleaned, WorkspaceRoot: workspaceRoot, Line: line, Column: column}, nil
}

// isContainerPath reports whether p is the container's /workspace or inside
// it.
func isContainerPath(p string) bool {
	return p == workspacefiles.ContainerWorkspace || strings.HasPrefix(p, workspacefiles.ContainerWorkspace+"/")
}

// cleanRelative normalises a caller-supplied path into a forward-slash path
// relative to the workspace root. Traversal ("..") is collapsed here; the
// store enforces the real containment guarantee (including symlinks).
func cleanRelative(relativePath string) string {
	relativePath = strings.TrimSpace(filepath.ToSlash(relativePath))
	if relativePath == "" {
		return ""
	}
	cleaned := path.Clean("/" + strings.TrimPrefix(relativePath, "/"))
	return strings.TrimPrefix(cleaned, "/")
}

// parseLineReference splits a line reference off rawPath: a "#L12" or
// "#12:3" fragment, or a ":12" or ":12:3" suffix. A query string is dropped.
func parseLineReference(rawPath string) (string, int, int) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return "", 0, 0
	}

	if hashIndex := strings.Index(rawPath, "#"); hashIndex >= 0 {
		fragment := rawPath[hashIndex+1:]
		rawPath = rawPath[:hashIndex]
		if queryIndex := strings.Index(rawPath, "?"); queryIndex >= 0 {
			rawPath = rawPath[:queryIndex]
		}
		if line, column := parseLineFragment(fragment); line > 0 {
			return strings.TrimSpace(rawPath), line, column
		}
	}
	if queryIndex := strings.Index(rawPath, "?"); queryIndex >= 0 {
		rawPath = rawPath[:queryIndex]
	}

	rawPath, line, column := splitLineSuffix(rawPath)
	return strings.TrimSpace(rawPath), line, column
}

// parseLineFragment reads "L12", "12", or "12:3" from a URL fragment, and
// zero when it names no positive line.
func parseLineFragment(fragment string) (int, int) {
	fragment = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(fragment), "l"))
	if fragment == "" {
		return 0, 0
	}
	parts := strings.SplitN(fragment, ":", 2)
	line, err := strconv.Atoi(parts[0])
	if err != nil || line <= 0 {
		return 0, 0
	}
	if len(parts) == 2 {
		column, err := strconv.Atoi(parts[1])
		if err == nil && column > 0 {
			return line, column
		}
	}
	return line, 0
}

// splitLineSuffix splits a trailing ":line" or ":line:column" off rawPath.
func splitLineSuffix(rawPath string) (string, int, int) {
	rawPath = strings.TrimSpace(rawPath)
	lastColon := strings.LastIndex(rawPath, ":")
	if lastColon < 0 {
		return rawPath, 0, 0
	}
	lastNumber, err := strconv.Atoi(rawPath[lastColon+1:])
	if err != nil || lastNumber <= 0 {
		return rawPath, 0, 0
	}

	beforeLast := rawPath[:lastColon]
	secondColon := strings.LastIndex(beforeLast, ":")
	if secondColon >= 0 {
		line, err := strconv.Atoi(beforeLast[secondColon+1:])
		if err == nil && line > 0 {
			return beforeLast[:secondColon], line, lastNumber
		}
	}
	return beforeLast, lastNumber, 0
}
