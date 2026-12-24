package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultAllowedRoots returns the process working directory when no roots are configured.
func DefaultAllowedRoots(configured []string) ([]string, error) {
	if len(configured) > 0 {
		return configured, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("resolve working directory: %w", err)
	}
	return []string{wd}, nil
}

// ConfineDir resolves path and requires it to stay inside one allowed root.
func ConfineDir(path string, roots []string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("directory path is required")
	}
	resolvedRoots, err := resolveRoots(roots)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", fmt.Errorf("stat path: %w", err)
	}
	if !info.IsDir() {
		real = filepath.Dir(real)
	}
	for _, root := range resolvedRoots {
		if insideRoot(root, real) {
			return real, nil
		}
	}
	return "", fmt.Errorf("path is outside ingest.allowed_roots")
}

// ConfineFile resolves a file path and requires the real target to stay inside root.
func ConfineFile(root, path string) (string, error) {
	resolvedRoot, err := resolveOneRoot(root)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if !insideRoot(resolvedRoot, real) {
		return "", fmt.Errorf("path is outside ingest root")
	}
	return real, nil
}

func resolveRoots(roots []string) ([]string, error) {
	defaults, err := DefaultAllowedRoots(roots)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(defaults))
	for _, root := range defaults {
		resolved, err := resolveOneRoot(root)
		if err != nil {
			return nil, err
		}
		out = append(out, resolved)
	}
	return out, nil
}

func resolveOneRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	return real, nil
}

func insideRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
