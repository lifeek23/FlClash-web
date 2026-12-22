package server

import (
	"bytes"
	"crypto/hmac"
	"encoding/json"
	"net"
	"testing"
	"time"
)

type mockSink struct {
	ch     chan string
	closed bool
}

func newMockSink() *mockSink {
	return &mockSink{ch: make(chan string, 16)}
}

func (m *mockSink) SendText(payload []byte) error {
	m.ch <- string(payload)
	return nil
}

func (m *mockSink) Close() error {
	m.closed = true
	return nil
}

func TestConcordResponderHandshake(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	token := "0123456789abcdef0123456789abcdef"
	errCh := make(chan error, 1)
	go func() {
		errCh <- performResponderHandshake(c1, token)
	}()

	// Initiator side (mimicking Concord Rust binary)
	initNonce := []byte("0123456789abcdef")
	if err := writeIPCFrame(c2, initNonce); err != nil {
		t.Fatalf("write initNonce: %v", err)
	}
	reply, err := readIPCFrame(c2)
	if err != nil {
		t.Fatalf("read responder reply: %v", err)
	}
	if len(reply) != concordNonceLen+concordProofLen {
		t.Fatalf("unexpected reply length: %d", len(reply))
	}
	respNonce := reply[:concordNonceLen]
	respProof := reply[concordNonceLen:]
	wantRespProof := concordProof(token, concordRoleResp, initNonce, respNonce)
	if !hmac.Equal(respProof, wantRespProof) {
		t.Fatalf("responder proof mismatch")
	}

	initProof := concordProof(token, concordRoleInit, initNonce, respNonce)
	if err := writeIPCFrame(c2, initProof); err != nil {
		t.Fatalf("write initProof: %v", err)
	}

	if err := <-errCh; err != nil {
		t.Fatalf("performResponderHandshake failed: %v", err)
	}
}

func TestBytePreservingResponseRewriteAndMultiplexing(t *testing.T) {
	bridgeConn, coreConn := net.Pipe()
	defer bridgeConn.Close()
	defer coreConn.Close()

	bridge := NewConcordBridgeWithConn(bridgeConn, "/srv/custom-data")
	defer bridge.Close()

	sinkA := newMockSink()
	sinkB := newMockSink()
	clientA := bridge.RegisterClient(sinkA)
	clientB := bridge.RegisterClient(sinkB)

	// Both clients send id=1 concurrently (proxy.watch & core.init).
	go func() {
		// Read request 1 (clientA proxy.watch)
		req1, err := readIPCFrame(coreConn)
		if err != nil {
			t.Errorf("read req1: %v", err)
			return
		}
		var r1 struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(req1, &r1)

		// Read request 2 (clientB core.init with virtual /data path)
		req2, err := readIPCFrame(coreConn)
		if err != nil {
			t.Errorf("read req2: %v", err)
			return
		}
		if !bytes.Contains(req2, []byte(`"/srv/custom-data"`)) {
			t.Errorf("expected virtual /data rewritten in req2, got: %s", string(req2))
		}
		var r2 struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(req2, &r2)

		// Reply to clientA's proxy.watch with exact Concord layout {"jsonrpc":"2.0","id":<up>,"result":{"sub":7,"snapshot":{"groups":[]}}}
		watchResp := []byte(`{"jsonrpc":"2.0","id":` + itoa(r1.ID) + `,"result":{"sub":7,"snapshot":{"groups":[]}}}`)
		_ = writeIPCFrame(coreConn, watchResp)

		// Reply to clientB's core.init
		initResp := []byte(`{"jsonrpc":"2.0","id":` + itoa(r2.ID) + `,"result":{}}`)
		_ = writeIPCFrame(coreConn, initResp)

		// Emit a $/event for sub 7 -> must route ONLY to clientA
		evt := []byte(`{"jsonrpc":"2.0","method":"$/event","params":{"sub":7,"seq":1,"data":[{"groups":[]}]}}`)
		_ = writeIPCFrame(coreConn, evt)
	}()

	if err := bridge.HandleClientFrame(clientA, []byte(`{"jsonrpc":"2.0","id":1,"method":"proxy.watch","params":{}}`)); err != nil {
		t.Fatalf("clientA proxy.watch failed: %v", err)
	}
	if err := bridge.HandleClientFrame(clientB, []byte(`{"jsonrpc":"2.0","id":1,"method":"core.init","params":{"home":"/data"}}`)); err != nil {
		t.Fatalf("clientB core.init failed: %v", err)
	}

	// Verify exact byte prefix on clientA's watch open response!
	wantWatch := `{"jsonrpc":"2.0","id":1,"result":{"sub":7,"snapshot":{"groups":[]}}}`
	select {
	case got := <-sinkA.ch:
		if got != wantWatch {
			t.Fatalf("clientA watch resp = %q, want %q", got, wantWatch)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for clientA watch response")
	}

	// Verify clientB got its own id=1 response
	wantInit := `{"jsonrpc":"2.0","id":1,"result":{}}`
	select {
	case got := <-sinkB.ch:
		if got != wantInit {
			t.Fatalf("clientB init resp = %q, want %q", got, wantInit)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for clientB init response")
	}

	// Verify $/event routed to clientA
	select {
	case got := <-sinkA.ch:
		if !bytes.Contains([]byte(got), []byte(`"sub":7`)) {
			t.Fatalf("unexpected event for clientA: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for clientA $/event")
	}

	// Disconnecting clientA must emit $/cancel for sub 7's upstream request ID!
	cancelCh := make(chan string, 1)
	go func() {
		frame, err := readIPCFrame(coreConn)
		if err == nil {
			cancelCh <- string(frame)
		}
	}()
	bridge.UnregisterClient(clientA)

	select {
	case got := <-cancelCh:
		if !bytes.Contains([]byte(got), []byte(`"method":"$/cancel"`)) {
			t.Fatalf("expected $/cancel on disconnect, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for $/cancel on client disconnect")
	}
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
