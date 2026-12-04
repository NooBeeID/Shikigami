//go:build !windows

package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// defaultBaseDir adalah induk direktori data (macOS: ~/Library/Application Support).
func defaultBaseDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("tidak bisa menentukan direktori home: %w", err)
	}
	return filepath.Join(home, "Library", "Application Support"), nil
}
