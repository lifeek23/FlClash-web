package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestPrefsMap(t *testing.T, dataDir string, values map[string]any) {
	t.Helper()
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("marshal prefs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "shared_preferences.json"), raw, 0o600); err != nil {
		t.Fatalf("write prefs: %v", err)
	}
}

func TestAutoStartOverride(t *testing.T) {
	t.Setenv("FLCLASH_ACCEPT_DISCLAIMER", "")
	settings := autoStartSettings{AcceptedDisclaimerVersion: 1}
	for _, value := range []string{"true", "1"} {
		t.Setenv("FLCLASH_AUTO_START", value)
		if !settings.enabled() || (autoStartSettings{}).enabled() {
			t.Fatal("override should enable replay only after disclaimer acceptance")
		}
	}
	settings.AutoRun = true
	for _, value := range []string{"false", "0", "invalid"} {
		t.Setenv("FLCLASH_AUTO_START", value)
		if settings.enabled() {
			t.Fatalf("unexpected replay when FLCLASH_AUTO_START=%q", value)
		}
	}
}

func TestLoadAutoStartSettings(t *testing.T) {
	t.Setenv("FLCLASH_AUTO_START", "")
	if _, ok := loadAutoStartSettings(t.TempDir()); ok {
		t.Fatalf("missing shared_preferences.json must return ok=false")
	}

	t.Run("enabled with full settings", func(t *testing.T) {
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config":          `{"appSettingProps":{"autoRun":true,"acceptedDisclaimerVersion":1},"patchClashConfig":{"secret":"my-secret","external-controller":"0.0.0.0:9090","external-controller-cors":false}}`,
			"flutter.host_credential": "user1:pass1",
		})
		got, ok := loadAutoStartSettings(dir)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if !got.enabled() {
			t.Fatalf("expected enabled()=true")
		}
		if got.Secret != "my-secret" || got.ExternalController != "0.0.0.0:9090" || got.HostCredential != "user1:pass1" {
			t.Fatalf("unexpected settings: %+v", got)
		}
		if got.ExternalControllerCors == nil || *got.ExternalControllerCors {
			t.Fatalf("expected ExternalControllerCors=false, got %v", got.ExternalControllerCors)
		}
	})

	t.Run("disclaimer not accepted without env", func(t *testing.T) {
		t.Setenv("FLCLASH_ACCEPT_DISCLAIMER", "")
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config": `{"appSettingProps":{"autoRun":true,"acceptedDisclaimerVersion":0}}`,
		})
		got, ok := loadAutoStartSettings(dir)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if got.enabled() {
			t.Fatalf("expected enabled()=false when disclaimer not accepted")
		}
	})

	t.Run("disclaimer accepted via env", func(t *testing.T) {
		t.Setenv("FLCLASH_ACCEPT_DISCLAIMER", "1")
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config": `{"appSettingProps":{"autoRun":true,"acceptedDisclaimerVersion":0}}`,
		})
		got, ok := loadAutoStartSettings(dir)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if !got.enabled() {
			t.Fatalf("expected enabled()=true with FLCLASH_ACCEPT_DISCLAIMER=1")
		}
	})

	t.Run("autoRun disabled", func(t *testing.T) {
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config": `{"appSettingProps":{"autoRun":false,"acceptedDisclaimerVersion":1}}`,
		})
		got, ok := loadAutoStartSettings(dir)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if got.enabled() {
			t.Fatalf("expected enabled()=false when autoRun is false")
		}
	})

	t.Run("inline JSON object tolerated", func(t *testing.T) {
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config": map[string]any{
				"appSettingProps": map[string]any{
					"autoRun":                   true,
					"acceptedDisclaimerVersion": 1,
				},
			},
		})
		got, ok := loadAutoStartSettings(dir)
		if !ok || !got.enabled() {
			t.Fatalf("expected inline flutter.config object to parse and enable autoRun, got ok=%v settings=%+v", ok, got)
		}
	})

	t.Run("malformed config", func(t *testing.T) {
		dir := t.TempDir()
		writeTestPrefsMap(t, dir, map[string]any{
			"flutter.config": "not-json",
		})
		if _, ok := loadAutoStartSettings(dir); ok {
			t.Fatalf("expected ok=false for malformed config")
		}
	})
}

func TestAutoStartCoreReplayAccepted(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "accepted.json"), []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("write accepted.json: %v", err)
	}

	bridgeConn, coreConn := net.Pipe()
	defer coreConn.Close()
	bridge := NewConcordBridgeWithConn(bridgeConn, dataDir)
	defer bridge.Close()

	settings := autoStartSettings{
		AutoRun:                   true,
		AcceptedDisclaimerVersion: 1,
		Secret:                    "sec-123",
		ExternalController:        "0.0.0.0:9090",
		HostCredential:            "u:p",
	}

	var gotMethods []string
	var gotApplyParams map[string]any
	coreErr := make(chan error, 1)
	go func() {
		wantMethods := []string{"core.hello", "core.init", "config.apply", "engine.start"}
		for _, want := range wantMethods {
			frame, err := readIPCFrame(coreConn)
			if err != nil {
				coreErr <- err
				return
			}
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(frame, &req); err != nil {
				coreErr <- err
				return
			}
			gotMethods = append(gotMethods, req.Method)
			if req.Method != want {
				coreErr <- errors.New("unexpected RPC: got " + req.Method + ", want " + want)
				return
			}
			if req.Method == "core.init" && !strings.Contains(string(req.Params), dataDir) {
				coreErr <- errors.New("core.init missing rewritten dataDir: " + string(req.Params))
				return
			}
			if req.Method == "config.apply" {
				if err := json.Unmarshal(req.Params, &gotApplyParams); err != nil {
					coreErr <- err
					return
				}
			}
			resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{}}`)
			if req.Method == "core.hello" {
				resp = []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{"protocol":1,"engine":{"state":"created"}}}`)
			}
			if err := writeIPCFrame(coreConn, resp); err != nil {
				coreErr <- err
				return
			}
		}
		coreErr <- nil
	}()

	if err := bridge.AutoStartCore(settings); err != nil {
		t.Fatalf("AutoStartCore() error: %v", err)
	}
	if err := <-coreErr; err != nil {
		t.Fatalf("fake core: %v", err)
	}
	if !bridge.IsRunning() || bridge.StartTimeMs() <= 0 {
		t.Fatalf("expected bridge running with StartTimeMs > 0, got running=%v start=%d", bridge.IsRunning(), bridge.StartTimeMs())
	}
	if len(gotMethods) != 4 {
		t.Fatalf("unexpected RPC sequence: %v", gotMethods)
	}

	source := gotApplyParams["source"].(map[string]any)
	replay := source["replay"].(map[string]any)
	if _, hasLegacy := replay["legacy"]; hasLegacy {
		t.Fatalf("accepted.json replay must not include legacy field: %v", replay)
	}
	platform := replay["platform"].(map[string]any)
	if platform["secret"] != "sec-123" || platform["hostCredential"] != "u:p" {
		t.Fatalf("unexpected platform input: %v", platform)
	}
}

func TestAutoStartCoreLegacyFallback(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "config.yaml"), []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	bridgeConn, coreConn := net.Pipe()
	defer coreConn.Close()
	bridge := NewConcordBridgeWithConn(bridgeConn, dataDir)
	defer bridge.Close()

	corsFalse := false
	settings := autoStartSettings{
		AutoRun:                   true,
		AcceptedDisclaimerVersion: 1,
		Secret:                    "legacy-sec",
		ExternalController:        "0.0.0.0:9090",
		ExternalControllerCors:    &corsFalse,
		HostCredential:            "lu:lp",
	}

	var gotApplyParams map[string]any
	coreErr := make(chan error, 1)
	go func() {
		wantMethods := []string{"core.hello", "core.init", "config.apply", "engine.start"}
		for _, want := range wantMethods {
			frame, err := readIPCFrame(coreConn)
			if err != nil {
				coreErr <- err
				return
			}
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(frame, &req); err != nil {
				coreErr <- err
				return
			}
			if req.Method != want {
				coreErr <- errors.New("unexpected RPC: got " + req.Method + ", want " + want)
				return
			}
			if req.Method == "config.apply" {
				_ = json.Unmarshal(req.Params, &gotApplyParams)
			}
			resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{}}`)
			if req.Method == "core.hello" {
				resp = []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{"protocol":1,"engine":{"state":"created"}}}`)
			}
			if err := writeIPCFrame(coreConn, resp); err != nil {
				coreErr <- err
				return
			}
		}
		coreErr <- nil
	}()

	if err := bridge.AutoStartCore(settings); err != nil {
		t.Fatalf("AutoStartCore() error: %v", err)
	}
	if err := <-coreErr; err != nil {
		t.Fatalf("fake core: %v", err)
	}

	replay := gotApplyParams["source"].(map[string]any)["replay"].(map[string]any)
	if _, hasLegacy := replay["legacy"]; !hasLegacy {
		t.Fatalf("expected legacy field when accepted.json is absent: %v", replay)
	}
	platform := replay["platform"].(map[string]any)
	if platform["secret"] != "legacy-sec" || platform["hostCredential"] != "lu:lp" || platform["externalController"] != "0.0.0.0:9090" {
		t.Fatalf("unexpected legacy platform input: %v", platform)
	}
	cors := platform["externalControllerCors"].(map[string]any)
	if cors["allowPrivateNetwork"] != false || len(cors["allowOrigins"].([]any)) != 0 {
		t.Fatalf("unexpected legacy cors: %v", cors)
	}
}

func TestAutoStartCoreMissingState(t *testing.T) {
	bridgeConn, coreConn := net.Pipe()
	defer coreConn.Close()
	bridge := NewConcordBridgeWithConn(bridgeConn, t.TempDir())
	defer bridge.Close()

	err := bridge.AutoStartCore(autoStartSettings{AutoRun: true, AcceptedDisclaimerVersion: 1})
	if err == nil {
		t.Fatalf("expected error when neither accepted.json nor config.yaml exists")
	}
}

func TestAutoStartCoreAlreadyRunning(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "accepted.json"), []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("write accepted.json: %v", err)
	}

	bridgeConn, coreConn := net.Pipe()
	defer coreConn.Close()
	bridge := NewConcordBridgeWithConn(bridgeConn, dataDir)
	defer bridge.Close()

	coreErr := make(chan error, 1)
	go func() {
		frame, err := readIPCFrame(coreConn)
		if err != nil {
			coreErr <- err
			return
		}
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(frame, &req); err != nil {
			coreErr <- err
			return
		}
		if req.Method != "core.hello" {
			coreErr <- errors.New("expected core.hello, got " + req.Method)
			return
		}
		resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{"protocol":1,"engine":{"state":"running"}}}`)
		coreErr <- writeIPCFrame(coreConn, resp)
	}()

	if err := bridge.AutoStartCore(autoStartSettings{AutoRun: true, AcceptedDisclaimerVersion: 1}); err != nil {
		t.Fatalf("AutoStartCore() error: %v", err)
	}
	if err := <-coreErr; err != nil {
		t.Fatalf("fake core: %v", err)
	}
	if !bridge.IsRunning() {
		t.Fatalf("expected bridge.IsRunning() == true")
	}
}

func TestAutoStartCoreYieldsToBrowserClient(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "accepted.json"), []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("write accepted.json: %v", err)
	}

	bridgeConn, coreConn := net.Pipe()
	defer coreConn.Close()
	bridge := NewConcordBridgeWithConn(bridgeConn, dataDir)
	defer bridge.Close()

	inApply := make(chan struct{})
	cancelSeen := make(chan bool, 1)
	sawEngineStart := make(chan bool, 1)
	go func() {
		for {
			frame, err := readIPCFrame(coreConn)
			if err != nil {
				return
			}
			var req struct {
				ID     *int64 `json:"id"`
				Method string `json:"method"`
			}
			if err := json.Unmarshal(frame, &req); err != nil {
				return
			}
			if req.Method == "$/cancel" {
				cancelSeen <- true
				return
			}
			if req.Method == "engine.start" {
				sawEngineStart <- true
				return
			}
			if req.Method == "config.apply" {
				close(inApply)
				// Intentionally block without replying to config.apply until cancelled.
				continue
			}
			resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"protocol":1,"engine":{"state":"created"}}}`)
			_ = writeIPCFrame(coreConn, resp)
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		errCh <- bridge.AutoStartCore(autoStartSettings{AutoRun: true, AcceptedDisclaimerVersion: 1})
	}()

	select {
	case <-inApply:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for config.apply")
	}

	browser := bridge.RegisterClient(newMockSink())
	defer bridge.UnregisterClient(browser)

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for AutoStartCore to yield")
	}

	select {
	case <-cancelSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("expected $/cancel for in-flight config.apply")
	}

	select {
	case <-sawEngineStart:
		t.Fatal("AutoStartCore must not send engine.start after yielding to browser client")
	default:
	}
}
