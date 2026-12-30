package server

import (
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

func newTestWebHandler(dataDir, resourceMode string) http.Handler {
	s := &WebServer{dataDir: dataDir, mux: http.NewServeMux()}
	s.registerRoutes(resourceMode)
	return s
}

func TestWebSnapshotDefersRuleProviderContent(t *testing.T) {
	webDataDir := t.TempDir()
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
	handler := newTestWebHandler(webDataDir, "local")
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

func TestWebRuntimeConfig(t *testing.T) {
	for _, mode := range []string{"", "local", "china", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			handler := newTestWebHandler(t.TempDir(), mode)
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
	handler := newTestWebHandler(t.TempDir(), "china")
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

func newTestWebServerForWS(t *testing.T, pingInterval, readTimeout time.Duration) (*WebServer, *httptest.Server, net.Conn) {
	t.Helper()
	bridgeConn, coreConn := net.Pipe()
	bridge := NewConcordBridgeWithConn(bridgeConn, t.TempDir())
	s := &WebServer{
		dataDir:                t.TempDir(),
		bridge:                 bridge,
		mux:                    http.NewServeMux(),
		wsPingIntervalOverride: pingInterval,
		wsReadTimeoutOverride:  readTimeout,
	}
	s.registerRoutes("local")
	ts := httptest.NewServer(s.mux)
	t.Cleanup(func() {
		ts.Close()
		bridge.Close()
		_ = coreConn.Close()
	})
	return s, ts, coreConn
}

func wsURLFromHTTP(httpURL, path string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http") + path
}

func TestWebSocketKeepalivePingPongKeepsIdleConnectionAlive(t *testing.T) {
	_, ts, coreConn := newTestWebServerForWS(t, 40*time.Millisecond, 140*time.Millisecond)

	// Echo one JSON-RPC response from fake core when the idle client finally sends a request.
	go func() {
		for {
			frame, err := readIPCFrame(coreConn)
			if err != nil {
				return
			}
			var req struct {
				ID int64 `json:"id"`
			}
			if json.Unmarshal(frame, &req) == nil {
				resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{"ok":true}}`)
				_ = writeIPCFrame(coreConn, resp)
			}
		}
	}()

	conn, _, _, err := ws.Dial(context.Background(), wsURLFromHTTP(ts.URL, "/ws/core"))
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}
	defer conn.Close()

	var pings atomic.Int64
	done := make(chan struct{})
	readerErr := make(chan error, 1)
	var writeMu sync.Mutex
	textCh := make(chan string, 4)

	go func() {
		defer close(done)
		r := wsutil.NewClientSideReader(conn)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			hdr, err := r.NextFrame()
			if err != nil {
				readerErr <- err
				return
			}
			switch hdr.OpCode {
			case ws.OpPing:
				payload, _ := io.ReadAll(r)
				pings.Add(1)
				writeMu.Lock()
				err := wsutil.WriteClientMessage(conn, ws.OpPong, payload)
				writeMu.Unlock()
				if err != nil {
					readerErr <- err
					return
				}
			case ws.OpText:
				buf, err := io.ReadAll(r)
				if err != nil {
					readerErr <- err
					return
				}
				textCh <- string(buf)
			case ws.OpClose:
				return
			default:
				_ = r.Discard()
			}
		}
	}()

	// Wait > 2x readTimeout with zero data frames; Pong responses must keep it alive.
	time.Sleep(320 * time.Millisecond)

	if got := pings.Load(); got < 3 {
		t.Fatalf("expected >= 3 server ping frames, got %d", got)
	}

	writeMu.Lock()
	err = wsutil.WriteClientMessage(conn, ws.OpText, []byte(`{"jsonrpc":"2.0","id":42,"method":"core.stats"}`))
	writeMu.Unlock()
	if err != nil {
		t.Fatalf("expected idle connection to remain writable after pings/pongs: %v", err)
	}

	select {
	case msg := <-textCh:
		if !strings.Contains(msg, `"id":42`) {
			t.Fatalf("unexpected reply: %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for JSON-RPC reply after idle keepalive window")
	}
}

func TestWebSocketReadTimeoutClosesUnresponsiveClient(t *testing.T) {
	s, ts, _ := newTestWebServerForWS(t, 40*time.Millisecond, 140*time.Millisecond)

	conn, _, _, err := ws.Dial(context.Background(), wsURLFromHTTP(ts.URL, "/ws/core"))
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}
	defer conn.Close()

	// Intentionally never reply to Ping frames -> server read deadline must fire and unregister client.
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		s.bridge.mu.Lock()
		n := s.bridge.externalClients
		s.bridge.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.bridge.mu.Lock()
	n := s.bridge.externalClients
	s.bridge.mu.Unlock()
	t.Fatalf("expected unresponsive WS client to be unregistered on read timeout, externalClients=%d", n)
}

func TestWebSocketConcurrentPingAndTextRace(t *testing.T) {
	_, ts, coreConn := newTestWebServerForWS(t, 15*time.Millisecond, 300*time.Millisecond)

	go func() {
		for {
			frame, err := readIPCFrame(coreConn)
			if err != nil {
				return
			}
			var req struct {
				ID int64 `json:"id"`
			}
			if json.Unmarshal(frame, &req) == nil {
				resp := []byte(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":{}}`)
				_ = writeIPCFrame(coreConn, resp)
			}
		}
	}()

	conn, _, _, err := ws.Dial(context.Background(), wsURLFromHTTP(ts.URL, "/ws/core"))
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}
	defer conn.Close()

	var writeMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)

	// Reader goroutine draining pings/pongs/responses
	done := make(chan struct{})
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			default:
			}
			_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			_, err := wsutil.ReadServerText(conn)
			if err != nil {
				return
			}
		}
	}()

	// Writer goroutine interleaving client Ping and Text frames
	go func() {
		defer wg.Done()
		for i := int64(1); i <= 15; i++ {
			writeMu.Lock()
			_ = wsutil.WriteClientMessage(conn, ws.OpPing, []byte("p"))
			_ = wsutil.WriteClientMessage(conn, ws.OpText, []byte(`{"jsonrpc":"2.0","id":`+itoa(i)+`,"method":"core.stats"}`))
			writeMu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		close(done)
		_ = conn.Close()
	}()

	wg.Wait()
}

func TestHandleFsInterfacesIncludesCoreState(t *testing.T) {
	s, ts, _ := newTestWebServerForWS(t, 25*time.Second, 90*time.Second)
	s.bridge.running.Store(true)
	s.bridge.startTimeMs.Store(1700000001234)

	resp, err := http.Get(ts.URL + "/api/fs/interfaces")
	if err != nil {
		t.Fatalf("GET /api/fs/interfaces failed: %v", err)
	}
	defer resp.Body.Close()

	var payload struct {
		IsListening       bool               `json:"isListening"`
		StartTimeMs       int64              `json:"startTimeMs"`
		NetworkInterfaces []netInterfaceInfo `json:"networkInterfaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.IsListening || payload.StartTimeMs != 1700000001234 {
		t.Fatalf("unexpected core state in /api/fs/interfaces: %+v", payload)
	}
}
