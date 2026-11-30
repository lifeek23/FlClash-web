package core

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBootSavedCoreSequence(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "config.yaml"), []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"", "init", "validate", "setup"} {
		t.Run("failure_"+failure, func(t *testing.T) {
			var calls []string
			run := func(name string) error {
				calls = append(calls, name)
				if failure == name {
					return errors.New("test rejection")
				}
				return nil
			}
			err := bootSavedCore(dataDir, savedCoreBootOps{
				init: func(params *InitParams) error {
					if params.HomeDir != dataDir || params.Version != 0 {
						t.Fatalf("unexpected init params: %+v", params)
					}
					return run("init")
				},
				validate: func(path string) error {
					if path != filepath.Join(dataDir, "config.yaml") {
						t.Fatalf("unexpected config path %q", path)
					}
					return run("validate")
				},
				setup: func(params *SetupParams) error {
					if params.Base != nil || len(params.SelectedMap) != 0 {
						t.Fatalf("unexpected setup params: %+v", params)
					}
					return run("setup")
				},
				start:    func() { calls = append(calls, "start") },
				shutdown: func() { calls = append(calls, "shutdown") },
			})
			want := map[string][]string{
				"":         {"init", "validate", "setup", "start"},
				"init":     {"init"},
				"validate": {"init", "validate", "shutdown"},
				"setup":    {"init", "validate", "setup", "shutdown"},
			}[failure]
			if !reflect.DeepEqual(calls, want) {
				t.Fatalf("calls = %v, want %v", calls, want)
			}
			if (err != nil) != (failure != "") {
				t.Fatalf("error = %v, injected failure %q", err, failure)
			}
		})
	}
}

func TestBootSavedCoreNeedsUsableConfig(t *testing.T) {
	for _, kind := range []string{"missing", "empty", "directory"} {
		t.Run(kind, func(t *testing.T) {
			dataDir := t.TempDir()
			configPath := filepath.Join(dataDir, "config.yaml")
			if kind == "empty" {
				if err := os.WriteFile(configPath, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			} else if kind == "directory" {
				if err := os.Mkdir(configPath, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			// Nil operations also prove no core function is called on this path.
			if err := bootSavedCore(dataDir, savedCoreBootOps{}); err == nil {
				t.Fatal("unusable config accepted")
			}
		})
	}
}

func TestSavedCoreAutostartDisabledByDefault(t *testing.T) {
	for _, value := range []string{"", "false", "0", "invalid"} {
		t.Setenv("FLCLASH_AUTO_START", value)
		startSavedCoreAtBoot()
	}
}
