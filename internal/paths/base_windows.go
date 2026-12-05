//go:build windows

package paths

import (
	"fmt"
	"os"
)

// defaultBaseDir adalah induk direktori data (Windows: %LOCALAPPDATA%).
func defaultBaseDir() (string, error) {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return v, nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("tidak bisa menentukan direktori data: %w", err)
	}
	return d, nil
}
