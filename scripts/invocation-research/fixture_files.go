package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

func packagePath(pkg string) string {
	if pkg == "materialization" {
		return "./pkg/engine/internal/session"
	}
	if pkg == "components" {
		return "./pkg/internal/invocation"
	}
	return "./pkg/" + pkg
}

func writeHashed(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
