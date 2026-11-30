package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// savedCoreBootOps keeps the boot sequence testable without opening listeners.
type savedCoreBootOps struct {
	init     func(*InitParams) error
	validate func(string) error
	setup    func(*SetupParams) error
	start    func()
	shutdown func()
}

func bootSavedCore(dataDir string, ops savedCoreBootOps) error {
	configPath := filepath.Join(dataDir, "config.yaml")
	info, err := os.Stat(configPath)
	if err != nil {
		return fmt.Errorf("saved config unavailable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("saved config must be a non-empty regular file")
	}
	if err := ops.init(&InitParams{HomeDir: dataDir, Version: 0}); err != nil {
		return fmt.Errorf("core init: %w", err)
	}
	// Setup normally falls back to a default config when parsing fails. Validate
	// first so a damaged saved config never starts that fallback at boot.
	if err := ops.validate(configPath); err != nil {
		ops.shutdown()
		return fmt.Errorf("saved config rejected: %w", err)
	}
	if err := ops.setup(&SetupParams{SelectedMap: map[string]string{}}); err != nil {
		ops.shutdown()
		return fmt.Errorf("saved config setup: %w", err)
	}
	ops.start()
	return nil
}

// Called once before serving the dashboard. Stopping the core from the UI stays
// effective until another explicit start or a process restart.
func startSavedCoreAtBoot() {
	enabled, _ := strconv.ParseBool(os.Getenv("FLCLASH_AUTO_START"))
	if !enabled {
		return
	}
	err := bootSavedCore(webDataDir, savedCoreBootOps{
		init: handleInit,
		validate: func(path string) error {
			_, err := loadConfig(path)
			return err
		},
		setup:    handleSetupConfig,
		start:    handleStartListener,
		shutdown: handleShutdown,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FlClash-web] Core autostart skipped: %v; dashboard remains available\n", err)
		return
	}
	webStartTimeMs.Store(time.Now().UnixMilli())
	fmt.Fprintln(os.Stderr, "[FlClash-web] Saved proxy core started")
}
