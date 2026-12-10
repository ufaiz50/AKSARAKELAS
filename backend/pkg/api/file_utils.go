package api

import (
	"os"
)

// createTempDir creates a temporary directory for file operations
func createTempDir() (string, error) {
	return os.MkdirTemp("", "docx_cover_*")
}

// removeTempDir removes a temporary directory and all its contents
func removeTempDir(dir string) {
	_ = os.RemoveAll(dir)
}

// writeFile writes bytes to a file path
func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0644)
}

// readFile reads bytes from a file path
func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
