package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/pspiagicw/dotback/config"
)

func isolateState(t *testing.T) {
	t.Helper()
	original := xdg.StateHome
	xdg.StateHome = t.TempDir()
	t.Cleanup(func() { xdg.StateHome = original })
}

func TestLastStatus(t *testing.T) {
	isolateState(t)
	if got, err := LastStatus(); err != nil || got != "No backup recorded yet." {
		t.Fatalf("initial status = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Dir(statusPath())); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading status should not create a directory: %v", err)
	}

	err := trackBackup("custom.toml", false, func() error {
		got, err := LastStatus()
		if err != nil || !strings.Contains(got, "(incomplete)") {
			t.Fatalf("running status = %q, %v", got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := LastStatus()
	if err != nil || !strings.HasSuffix(got, " (successful)\nConfig: custom.toml") {
		t.Fatalf("completed status = %q, %v", got, err)
	}
	stamp, _, _ := strings.Cut(strings.TrimPrefix(got, "Last backup: "), " ")
	if _, err := time.Parse(time.RFC3339, stamp); err != nil {
		t.Fatal(err)
	}

	previewed := false
	err = trackBackup("", true, func() error {
		previewed = true
		return nil
	})
	if err != nil || !previewed {
		t.Fatalf("dry run did not complete: %v", err)
	}
	if after, err := LastStatus(); err != nil || after != got {
		t.Fatalf("dry run changed status to %q, %v", after, err)
	}
}

func TestCopyResult(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	src := filepath.Join(root, "example")
	if err := os.MkdirAll(filepath.Join(src, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"keep", "skip"} {
		if err := os.WriteFile(filepath.Join(src, file), []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{
		StoreDir: filepath.Join(root, "store"),
		Rules:    map[string]*config.BackupRule{"example": {Location: src}},
		Ignore:   []string{filepath.Join(src, "sk*")},
	}
	run := func() error {
		return runBackup(cfg, &opts{}, []string{"example"})
	}
	if err := trackBackup("", false, run); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(cfg.StoreDir, "example")
	if data, err := os.ReadFile(filepath.Join(dest, "keep")); err != nil || string(data) != "keep" {
		t.Fatalf("copy = %q, %v", data, err)
	}
	for _, file := range []string{".git", "skip"} {
		if _, err := os.Stat(filepath.Join(dest, file)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %q to be skipped, got %v", file, err)
		}
	}

	// An existing file cannot be used as the destination directory.
	cfg.StoreDir = filepath.Join(dest, "keep")
	if err := trackBackup("", false, run); err == nil {
		t.Fatal("expected copy error")
	}
	if got, err := LastStatus(); err != nil || !strings.Contains(got, "(failed)") {
		t.Fatalf("failed status = %q, %v", got, err)
	}
}

func TestAfterBackupFailure(t *testing.T) {
	isolateState(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-command")
	cfg := &config.Config{
		StoreDir:    dir,
		AfterBackup: []string{missing},
		Commands:    [][]string{{missing}},
	}
	err := trackBackup("", false, func() error { return runAfterBackup(cfg, &opts{}) })
	if err == nil {
		t.Fatal("missing command should fail")
	}
	if got, err := LastStatus(); err != nil || !strings.Contains(got, "(failed)") {
		t.Fatalf("after-backup status = %q, %v", got, err)
	}
}

func TestInvalidStatus(t *testing.T) {
	isolateState(t)
	if err := os.MkdirAll(filepath.Dir(statusPath()), 0700); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"{", "{}"} {
		if err := os.WriteFile(statusPath(), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LastStatus(); err == nil {
			t.Fatalf("accepted invalid status %q", data)
		}
	}
}
