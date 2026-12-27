package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestAfterBackupStoreDir(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), "Sam's backups")
	cfg := &Config{
		StoreDir: storeDir,
		AfterBackup: []string{
			"tar -C $storeDir -czvf archive.tar.gz .",
			"copy \"${storeDir}/archive.tar.gz\" $STOREDIR",
		},
	}
	sanitizeConfig(cfg)
	want := [][]string{
		{"tar", "-C", storeDir, "-czvf", "archive.tar.gz", "."},
		{"copy", storeDir + "/archive.tar.gz", storeDir},
	}
	if !reflect.DeepEqual(cfg.Commands, want) {
		t.Fatalf("commands = %q, want %q", cfg.Commands, want)
	}
}
