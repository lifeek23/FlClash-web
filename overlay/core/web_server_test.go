package core

import (
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/config"
)

func TestWebSnapshotDefersRuleProviderContent(t *testing.T) {
	previousDataDir := webDataDir
	webDataDir = t.TempDir()
	t.Cleanup(func() { webDataDir = previousDataDir })
	files := map[string]string{
		"profiles/providers/123/rules/rule-cache": "serialized rules",
		"profiles/providers/123/proxies/provider": "proxy nodes",
		"profiles/providers/other/rules/fallback": "different rule source",
		"profiles/123.yaml":                       "profile content",
		"database.sqlite":                         "profile metadata",
		"shared_preferences.json":                 "application preferences",
	}
	for name, content := range files {
		destination := filepath.Join(webDataDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	handler := newWebServerHandler(nil, "local")
	request := httptest.NewRequest(http.MethodGet, "/api/fs/snapshot", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != "gzip" ||
		response.Header().Get("Vary") != "Accept-Encoding" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("snapshot returned HTTP %d, headers %v", response.Code, response.Header())
	}
	decoded, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer decoded.Close()
	var snapshot struct{ Entries []vfsEntry }
	if err := json.NewDecoder(decoded).Decode(&snapshot); err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]vfsEntry)
	for _, entry := range snapshot.Entries {
		entries[entry.Path] = entry
	}
	const ruleCache = "profiles/providers/123/rules/rule-cache"
	for name, content := range files {
		entry, found := entries["/data/"+name]
		if !found || entry.IsDir || entry.Size != int64(len(content)) || entry.MtimeMs == 0 {
			t.Fatalf("snapshot lacks file metadata for %s: %+v", name, entry)
		}
		expected := base64.StdEncoding.EncodeToString([]byte(content))
		if name == ruleCache {
			expected = ""
		}
		if entry.ContentBase64 != expected {
			t.Errorf("snapshot returned unexpected inline content for %s", name)
		}
	}
	readResponse := httptest.NewRecorder()
	handler.ServeHTTP(readResponse, httptest.NewRequest(http.MethodGet, "/api/fs/read?path=/data/"+ruleCache, nil))
	if readResponse.Code != http.StatusOK || readResponse.Body.String() != files[ruleCache] ||
		readResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("rule cache did not remain available to VFS after deferring snapshot content")
	}
}

func TestWebCoreListenerIssue(t *testing.T) {
	configMu.Lock()
	previousConfig := currentConfig
	currentConfig = &config.Config{
		General: &config.General{Inbound: config.Inbound{MixedPort: 65535}},
	}
	configMu.Unlock()
	previousRunning := isRunning.Load()
	t.Cleanup(func() {
		configMu.Lock()
		currentConfig = previousConfig
		configMu.Unlock()
		isRunning.Store(previousRunning)
	})

	handler := newWebServerHandler(nil, "local")
	for _, scenario := range []struct {
		running bool
		want    *corePortIssue
	}{
		{running: true, want: &corePortIssue{Kind: "mixed-port", Port: 65535, Protocol: "TCP"}},
		{running: false},
	} {
		isRunning.Store(scenario.running)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/core/listener-status", nil))
		var status struct{ Issue *corePortIssue }
		if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
			!reflect.DeepEqual(status.Issue, scenario.want) {
			t.Fatalf("running=%v: HTTP %d, issue %v, want %v", scenario.running, response.Code, status.Issue, scenario.want)
		}
	}
}

func TestWebRuntimeConfig(t *testing.T) {
	for _, mode := range []string{"", "local", "china", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			handler := newWebServerHandler(nil, mode)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/flclash-runtime.json", nil))
			if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" {
				t.Fatalf("runtime config returned HTTP %d, headers %v", response.Code, response.Header())
			}
			expected := "local"
			if mode == "china" {
				expected = mode
			}
			if got := response.Body.String(); got != `{"assetMode":"`+expected+`"}` {
				t.Errorf("runtime config: got %q, want assetMode %q", got, expected)
			}
		})
	}
	handler := newWebServerHandler(nil, "china")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil))
	if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unknown API route returned HTTP %d, headers %v", response.Code, response.Header())
	}
}

func TestPrioritizeRequestLanInterface(t *testing.T) {
	tests := []struct {
		name    string
		ifaces  []netInterfaceInfo
		reqHost string
		envLan  string
		want    []netInterfaceInfo
	}{
		{
			name: "TUN active with LAN IP at index 1 keeps TUN first",
			ifaces: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
			},
			reqHost: "192.168.5.66:80",
			want: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
			},
		},
		{
			name: "TUN active moves LAN IP from index 2 to right after TUN",
			ifaces: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
			},
			reqHost: "192.168.5.66",
			want: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
			},
		},
		{
			name: "TUN active inserts missing request LAN IP after TUN",
			ifaces: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
			reqHost: "192.168.5.66",
			want: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
		},
		{
			name: "custom named TUN stays at index 0",
			ifaces: []netInterfaceInfo{
				{Name: "customtun0", Addresses: []string{"28.0.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
			reqHost: "192.168.5.66",
			want: []netInterfaceInfo{
				{Name: "customtun0", Addresses: []string{"28.0.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
		},
		{
			name: "reqHost matching TUN IP does not duplicate or demote TUN",
			ifaces: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
			},
			reqHost: "198.18.0.1",
			want: []netInterfaceInfo{
				{Name: "FlClash", Addresses: []string{"198.18.0.1"}, IsTun: true},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
			},
		},
		{
			name: "TUN inactive moves request LAN IP to index 0",
			ifaces: []netInterfaceInfo{
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
			},
			reqHost: "192.168.5.66",
			want: []netInterfaceInfo{
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth1", Addresses: []string{"172.22.0.99"}},
			},
		},
		{
			name: "TUN inactive inserts FLCLASH_LAN_IP at index 0",
			ifaces: []netInterfaceInfo{
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
			envLan: "192.168.5.66",
			want: []netInterfaceInfo{
				{Name: "eth0", Addresses: []string{"192.168.5.66"}},
				{Name: "eth0", Addresses: []string{"172.17.0.2"}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := append([]netInterfaceInfo(nil), tc.ifaces...)
			got := prioritizeRequestLanInterface(tc.ifaces, tc.reqHost, tc.envLan)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("prioritizeRequestLanInterface() = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(tc.ifaces, orig) {
				t.Fatalf("input slice mutated: got %+v, want %+v", tc.ifaces, orig)
			}
		})
	}
}
