package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// loadBaseline reads the baseline. exists is false when the file is missing.
func loadBaseline(file string) (entries []Violation, exists bool, err error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, true, fmt.Errorf("parse %s: %w", file, err)
	}
	return entries, true, nil
}

func saveBaseline(file string, entries []Violation) error {
	sorted := append([]Violation(nil), entries...)
	sortViolations(sorted)
	if sorted == nil {
		sorted = []Violation{}
	}
	data, err := json.MarshalIndent(sorted, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// compare splits current violations into fresh (not in the baseline) and
// known (in the baseline), and returns baseline entries that no longer occur.
func compare(current, baseline []Violation) (fresh, known, stale []Violation) {
	inBaseline := make(map[string]bool, len(baseline))
	for _, v := range baseline {
		inBaseline[v.key()] = true
	}
	inCurrent := make(map[string]bool, len(current))
	for _, v := range current {
		inCurrent[v.key()] = true
		if inBaseline[v.key()] {
			known = append(known, v)
		} else {
			fresh = append(fresh, v)
		}
	}
	for _, v := range baseline {
		if !inCurrent[v.key()] {
			stale = append(stale, v)
		}
	}
	sortViolations(stale)
	return fresh, known, stale
}
