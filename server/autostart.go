package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const autoStartRPCTimeout = 30 * time.Second

type autoStartSettings struct {
	AutoRun                   bool
	AcceptedDisclaimerVersion int
	Secret                    string
	ExternalController        string
	ExternalControllerCors    *bool
	HostCredential            string
}

func (s autoStartSettings) enabled() bool {
	// Preserve the fork's explicit container setting while using the UI
	// preference when unset. Neither path overrides disclaimer acceptance.
	autoRun := s.AutoRun
	if value := strings.TrimSpace(os.Getenv("FLCLASH_AUTO_START")); value != "" {
		autoRun, _ = strconv.ParseBool(value)
	}
	return autoRun && (s.AcceptedDisclaimerVersion >= 1 || os.Getenv("FLCLASH_ACCEPT_DISCLAIMER") == "1")
}

// loadAutoStartSettings reads the persisted FlClash preferences needed to
// replay the saved core state headlessly without modifying accepted.json.
func loadAutoStartSettings(dataDir string) (autoStartSettings, bool) {
	raw, err := os.ReadFile(filepath.Join(dataDir, "shared_preferences.json"))
	if err != nil {
		return autoStartSettings{}, false
	}
	var prefs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return autoStartSettings{}, false
	}
	configRaw, ok := prefs["flutter.config"]
	if !ok {
		return autoStartSettings{}, false
	}
	// Normally a JSON-encoded string, but tolerate an inline JSON object.
	var configText string
	if err := json.Unmarshal(configRaw, &configText); err != nil {
		configText = string(configRaw)
	}
	var cfg struct {
		AppSettingProps struct {
			AutoRun                   bool `json:"autoRun"`
			AcceptedDisclaimerVersion int  `json:"acceptedDisclaimerVersion"`
		} `json:"appSettingProps"`
		PatchClashConfig struct {
			Secret                 string `json:"secret"`
			ExternalController     string `json:"external-controller"`
			ExternalControllerCors *bool  `json:"external-controller-cors"`
		} `json:"patchClashConfig"`
	}
	if err := json.Unmarshal([]byte(configText), &cfg); err != nil {
		return autoStartSettings{}, false
	}

	settings := autoStartSettings{
		AutoRun:                   cfg.AppSettingProps.AutoRun,
		AcceptedDisclaimerVersion: cfg.AppSettingProps.AcceptedDisclaimerVersion,
		Secret:                    cfg.PatchClashConfig.Secret,
		ExternalController:        cfg.PatchClashConfig.ExternalController,
		ExternalControllerCors:    cfg.PatchClashConfig.ExternalControllerCors,
	}

	if credRaw, ok := prefs["flutter.host_credential"]; ok {
		var cred string
		if err := json.Unmarshal(credRaw, &cred); err == nil {
			settings.HostCredential = strings.TrimSpace(cred)
		}
	}
	return settings, true
}

func buildReplayApplyParams(settings autoStartSettings, useLegacy bool) (json.RawMessage, error) {
	platform := map[string]any{}
	if strings.TrimSpace(settings.ExternalController) != "" && strings.TrimSpace(settings.Secret) != "" {
		platform["secret"] = settings.Secret
	}
	if strings.TrimSpace(settings.HostCredential) != "" {
		platform["hostCredential"] = settings.HostCredential
	}

	replay := map[string]any{
		"platform": platform,
	}
	if useLegacy {
		platform["externalController"] = settings.ExternalController
		corsEnabled := true
		if settings.ExternalControllerCors != nil {
			corsEnabled = *settings.ExternalControllerCors
		}
		allowOrigins := []string{}
		if corsEnabled {
			allowOrigins = []string{"*"}
		}
		platform["externalControllerCors"] = map[string]any{
			"allowOrigins":        allowOrigins,
			"allowPrivateNetwork": corsEnabled,
		}
		replay["legacy"] = map[string]any{}
	}

	payload := map[string]any{
		"source": map[string]any{
			"replay": replay,
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

type rpcCaptureSink struct {
	mu     sync.Mutex
	ch     chan []byte
	closed bool
}

func newRPCCaptureSink() *rpcCaptureSink {
	return &rpcCaptureSink{ch: make(chan []byte, 16)}
}

func (s *rpcCaptureSink) SendText(payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	cp := append([]byte(nil), payload...)
	select {
	case s.ch <- cp:
	default:
	}
	return nil
}

func (s *rpcCaptureSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	return nil
}

type rpcResponse struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"error"`
}

func (b *ConcordBridge) callRPC(
	ctx context.Context,
	client *bridgeClient,
	sink *rpcCaptureSink,
	id int64,
	method string,
	params json.RawMessage,
) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame := buildJSONRPCRequest(id, method, params)
	if err := b.HandleClientFrame(client, frame); err != nil {
		return nil, err
	}
	timer := time.NewTimer(autoStartRPCTimeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case payload, ok := <-sink.ch:
			if !ok {
				return nil, errors.New("rpc sink closed")
			}
			var resp rpcResponse
			if err := json.Unmarshal(payload, &resp); err != nil {
				continue
			}
			if resp.ID != id {
				continue
			}
			if resp.Error != nil {
				return nil, fmt.Errorf("%s failed: code=%d message=%s", method, resp.Error.Code, resp.Error.Message)
			}
			return resp.Result, nil
		case <-timer.C:
			return nil, fmt.Errorf("%s timed out after %s", method, autoStartRPCTimeout)
		}
	}
}

func fileExistsNonEmpty(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// AutoStartCore starts the Concord engine headlessly using its native
// source.replay mechanism so saved profiles, selections, patches, and host
// settings are restored without rewriting accepted.json.
func (b *ConcordBridge) AutoStartCore(settings autoStartSettings) error {
	acceptedPath := filepath.Join(b.dataDir, "accepted.json")
	legacyConfigPath := filepath.Join(b.dataDir, "config.yaml")

	hasAccepted := fileExistsNonEmpty(acceptedPath)
	hasLegacy := !hasAccepted && fileExistsNonEmpty(legacyConfigPath)
	if !hasAccepted && !hasLegacy {
		return fmt.Errorf("no saved core state found in %s (neither accepted.json nor config.yaml)", b.dataDir)
	}

	ctx, finish, ok := b.beginAutoStart()
	if !ok {
		return nil
	}
	defer finish()

	sink := newRPCCaptureSink()
	client := b.registerInternalClient(sink)
	defer func() {
		b.UnregisterClient(client)
		_ = sink.Close()
	}()

	var id int64
	nextID := func() int64 {
		id++
		return id
	}

	helloParams := json.RawMessage(`{"protocol":{"min":1,"max":1},"client":{"name":"flclash-web","version":"headless"}}`)
	helloResult, err := b.callRPC(ctx, client, sink, nextID(), "core.hello", helloParams)
	if err != nil {
		return err
	}
	var hello struct {
		Engine struct {
			State string `json:"state"`
		} `json:"engine"`
	}
	_ = json.Unmarshal(helloResult, &hello)

	if hello.Engine.State == "running" {
		b.running.Store(true)
		if b.startTimeMs.Load() == 0 {
			b.startTimeMs.Store(time.Now().UnixMilli())
		}
		return nil
	}

	if hello.Engine.State == "" || hello.Engine.State == "created" {
		if _, err := b.callRPC(ctx, client, sink, nextID(), "core.init", json.RawMessage(`{"home":"/data"}`)); err != nil {
			return err
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	applyParams, err := buildReplayApplyParams(settings, hasLegacy)
	if err != nil {
		return err
	}
	if _, err := b.callRPC(ctx, client, sink, nextID(), "config.apply", applyParams); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := b.callRPC(ctx, client, sink, nextID(), "engine.start", nil); err != nil {
		return err
	}
	return nil
}

// maybeAutoStart launches the headless replay sequence in the background when
// Auto Run is enabled in persisted UI settings or the environment.
func (s *WebServer) maybeAutoStart() {
	settings, ok := loadAutoStartSettings(s.dataDir)
	if !ok || !settings.enabled() {
		return
	}
	go func() {
		err := s.bridge.AutoStartCore(settings)
		if errors.Is(err, context.Canceled) {
			log.Printf("[FlClash-web] Headless auto-start yielded to active Web UI client")
			return
		}
		if err != nil {
			log.Printf("[FlClash-web] Headless auto-start skipped: %v", err)
			return
		}
		log.Printf("[FlClash-web] Headless auto-start succeeded (dataDir=%s)", s.dataDir)
	}()
}
