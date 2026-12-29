package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	mapset "github.com/deckarep/golang-set/v2"
	cp "github.com/otiai10/copy"
	"github.com/pspiagicw/dotback/config"
	"github.com/pspiagicw/goreland"
)

type opts struct {
	dryRun bool
	ignore bool
	args   []string
}

func Backup(configPath string, dryRun bool, ignore bool, rules []string) error {

	configFile := config.NewConfig(configPath)

	o := &opts{
		dryRun: dryRun,
		ignore: ignore,
		args:   rules,
	}

	selected := filterRules(configFile, o)
	logRules(selected, o)

	return trackBackup(configPath, dryRun, func() error {
		return runBackup(configFile, o, selected)
	})
}

func logRules(rules []string, o *opts) {

	if len(rules) == 0 {
		goreland.LogFatal("No rules to execute, check command or arguments.")
	}

	if o.ignore {
		goreland.LogInfo("Ignoring rules: %s", o.args)
	}

	goreland.LogInfo("Executing rules: %s", rules)
	goreland.Confirm("Do you want to start the backup ?", "User cancelled the backup")
}

func runBackup(configFile *config.Config, o *opts, rules []string) error {
	var copyErr error
	for _, rule := range rules {
		if err := executeRule(configFile, rule, o); err != nil {
			copyErr = errors.Join(copyErr, err)
		}
	}
	if copyErr != nil {
		return copyErr
	}
	return postBackup(configFile, o)
}

func filterRules(configFile *config.Config, o *opts) []string {

	keys := mapset.NewSetFromMapKeys(configFile.Rules)
	args := mapset.NewSet(o.args...)

	// If no args given, execute everything (only when ignore not given)
	if !o.ignore && len(o.args) == 0 {
		args = keys
	}

	var results mapset.Set[string]

	if o.ignore {
		results = keys.Difference(args)
	} else {
		results = keys.Intersect(args)
	}

	return results.ToSlice()
}

func postBackup(configFile *config.Config, o *opts) error {
	goreland.LogInfo("Backup complete!")
	if len(configFile.AfterBackup) > 0 {
		goreland.Confirm("Run the after-backup procedure ?", "User cancelled the after-backup procedure.")
		if err := runAfterBackup(configFile, o); err != nil {
			return err
		}
	}

	goreland.LogSuccess("Backup successful!")
	return nil
}

func executeRule(configFile *config.Config, name string, o *opts) error {

	rule := configFile.Rules[name]

	goreland.LogInfo("Backing up [%s]", name)

	src := rule.Location
	dest := filepath.Join(configFile.StoreDir, filepath.Base(src))

	if o.dryRun {
		goreland.LogInfo("Move %s -> %s", src, dest)
		return nil
	}

	// CopyIgnoreGit logs errors without returning them. Keep its skip rules
	// but propagate failures so they cannot be recorded as a successful backup.
	err := cp.Copy(src, dest, cp.Options{Skip: func(info os.FileInfo, path, _ string) (bool, error) {
		if info.IsDir() && filepath.Base(path) == ".git" {
			return true, nil
		}
		for _, pattern := range configFile.Ignore {
			if match, err := filepath.Match(pattern, path); err != nil || match {
				return match, err
			}
		}
		return false, nil
	}})
	if err != nil {
		return fmt.Errorf("copying %s: %w", src, err)
	}
	return nil
}

func runAfterBackup(configFile *config.Config, opts *opts) error {

	for i := range configFile.AfterBackup {
		cmd := configFile.AfterBackup[i]
		command := configFile.Commands[i]

		goreland.LogExecSimple(cmd)

		if opts.dryRun {
			continue
		}

		if len(command) == 0 {
			return fmt.Errorf("empty after-backup command at position %d", i+1)
		}
		err := goreland.ExecuteDir(command[0], command[1:], []string{}, configFile.StoreDir)
		if err != nil {
			return fmt.Errorf("after-backup command %d: %w", i+1, err)
		}
	}
	return nil
}
