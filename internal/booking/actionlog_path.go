package booking

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ResolveActionLogPath returns the JSONL file path for this server/process run.
func ResolveActionLogPath() (string, error) {
	dir := strings.TrimSpace(os.Getenv("ACTION_LOG_DIR"))
	if dir == "" {
		dir = filepath.Join("logs", "runs")
	}
	if !filepath.IsAbs(dir) {
		if wd, err := os.Getwd(); err == nil {
			dir = filepath.Join(wd, dir)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := time.Now().UTC().Format("20060102T150405Z") + ".jsonl"
	return filepath.Join(dir, name), nil
}
