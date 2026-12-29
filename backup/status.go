package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/adrg/xdg"
	"github.com/pspiagicw/goreland"
)

type backupStatus struct {
	Started time.Time `json:"started"`
	Result  string    `json:"result"`
	Config  string    `json:"config,omitempty"`
}

func statusPath() string {
	return filepath.Join(xdg.StateHome, "dotback", "last-backup.json")
}

// LastStatus can be used even if the config or backup source is no longer available.
func LastStatus() (string, error) {
	data, err := os.ReadFile(statusPath())
	if errors.Is(err, os.ErrNotExist) {
		return "No backup recorded yet.", nil
	}
	if err != nil {
		return "", err
	}

	var status backupStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return "", fmt.Errorf("reading last backup status: %w", err)
	}
	if status.Started.IsZero() || (status.Result != "successful" && status.Result != "failed" && status.Result != "incomplete") {
		return "", errors.New("invalid last backup status")
	}

	message := fmt.Sprintf("Last backup: %s (%s)", status.Started.Format(time.RFC3339), status.Result)
	if status.Config != "" {
		message += fmt.Sprintf("\nConfig: %s", status.Config)
	}
	return message, nil
}

func trackBackup(configPath string, dryRun bool, run func() error) error {
	if dryRun {
		return run()
	}

	// Leave an incomplete record if the process exits before the last step.
	status := backupStatus{Started: time.Now(), Config: configPath, Result: "incomplete"}
	status.save()

	err := run()
	if err != nil {
		status.Result = "failed"
	} else {
		status.Result = "successful"
	}
	status.save()
	return err
}

// A state directory that isn't writable should not prevent a backup.
func (s backupStatus) save() {
	if err := s.write(statusPath()); err != nil {
		goreland.LogError("Could not save backup status: %v", err)
	}
}

func (s backupStatus) write(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	// Replace the old record only after the new one is fully written.
	f, err := os.CreateTemp(dir, ".last-backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())

	writeErr := json.NewEncoder(f).Encode(s)
	if err := f.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(f.Name(), path)
}
