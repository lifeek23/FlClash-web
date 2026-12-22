package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	concordIPCLabel     = "concord-ipc/1"
	concordRoleInit     = byte(1)
	concordRoleResp     = byte(2)
	concordNonceLen     = 16
	concordProofLen     = 32
	concordMaxFrameSize = 64 * 1024 * 1024
)

var (
	jsonrpcRespPrefix = []byte(`{"jsonrpc":"2.0","id":`)
	openedSubMarker   = []byte(`,"result":{"sub":`)
	eventMethodMarker = []byte(`"$/event"`)
	subKeyMarker      = []byte(`"sub"`)
	dataKeyMarker     = []byte(`"data"`)
)

// ClientSink represents one connected browser WebSocket client on the bridge.
type ClientSink interface {
	SendText(payload []byte) error
	Close() error
}

type pendingCall struct {
	client *bridgeClient
	origID int64
	method string
}

type subOwner struct {
	client     *bridgeClient
	origReqID  int64
	upstreamID int64
	method     string
}

type bridgeClient struct {
	sink      ClientSink
	internal  bool
	reqMap    map[int64]int64 // client origID -> upstreamID (in-flight)
	subReqMap map[int64]int64 // client origID -> upstreamID (open subscription)
	subs      map[int64]int64 // subID -> upstreamReqID
}

// ConcordBridge manages a persistent Concord desktop child process and
// multiplexes multiple WebSocket JSON-RPC 2.0 clients onto its single Unix IPC socket.
type ConcordBridge struct {
	binPath string
	dataDir string

	mu       sync.Mutex
	closed   bool
	conn     net.Conn
	writeMu  sync.Mutex
	cmd      *exec.Cmd
	sockPath string
	readyCh  chan struct{}
	startErr error

	nextUpstreamID  atomic.Int64
	clients         map[*bridgeClient]struct{}
	externalClients int
	autoStartGen    uint64
	autoStartCancel context.CancelFunc
	pending         map[int64]pendingCall
	subs            map[int64]subOwner

	running          atomic.Bool
	startTimeMs      atomic.Int64
	trackedTunDevice atomic.Value // string
}

func NewConcordBridge(binPath string, dataDir string) *ConcordBridge {
	b := &ConcordBridge{
		binPath: binPath,
		dataDir: dataDir,
		clients: make(map[*bridgeClient]struct{}),
		pending: make(map[int64]pendingCall),
		subs:    make(map[int64]subOwner),
	}
	b.trackedTunDevice.Store("")
	return b
}

// NewConcordBridgeWithConn creates a bridge attached to an already-authenticated
// net.Conn (primarily for unit tests).
func NewConcordBridgeWithConn(conn net.Conn, dataDir string) *ConcordBridge {
	b := NewConcordBridge("", dataDir)
	b.conn = conn
	b.readyCh = make(chan struct{})
	close(b.readyCh)
	go b.readLoop(conn)
	return b
}

func (b *ConcordBridge) IsRunning() bool {
	return b.running.Load()
}

func (b *ConcordBridge) StartTimeMs() int64 {
	if !b.running.Load() {
		return 0
	}
	return b.startTimeMs.Load()
}

func (b *ConcordBridge) TrackedTunDevice() string {
	if v, ok := b.trackedTunDevice.Load().(string); ok {
		return v
	}
	return ""
}

func resolveConcordBinary(explicit string) (string, error) {
	candidates := []string{}
	if strings.TrimSpace(explicit) != "" {
		candidates = append(candidates, strings.TrimSpace(explicit))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "concord"),
			filepath.Join(dir, "FlClashCore"),
		)
	}
	candidates = append(candidates,
		"/usr/local/bin/concord",
		"/usr/bin/concord",
	)
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	if found, err := exec.LookPath("concord"); err == nil {
		return found, nil
	}
	return "", errors.New("concord binary not found (set --concord-bin or FLCLASH_CONCORD_BIN)")
}

// Start spawns the Concord child process and completes the concord-ipc/1 handshake.
func (b *ConcordBridge) Start() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errors.New("concord bridge is closed")
	}
	if b.conn != nil {
		b.mu.Unlock()
		return nil
	}
	readyCh := make(chan struct{})
	b.readyCh = readyCh
	b.startErr = nil
	b.mu.Unlock()

	err := b.spawnAndHandshake()
	b.mu.Lock()
	b.startErr = err
	close(readyCh)
	b.mu.Unlock()
	return err
}

func (b *ConcordBridge) ensureConnected() (net.Conn, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errors.New("concord bridge is closed")
	}
	if b.conn != nil {
		c := b.conn
		b.mu.Unlock()
		return c, nil
	}
	readyCh := b.readyCh
	if readyCh == nil {
		readyCh = make(chan struct{})
		b.readyCh = readyCh
		b.startErr = nil
		b.mu.Unlock()
		err := b.spawnAndHandshake()
		b.mu.Lock()
		b.startErr = err
		c := b.conn
		close(readyCh)
		b.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	b.mu.Unlock()

	<-readyCh
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil {
		return b.conn, nil
	}
	if b.startErr != nil {
		return nil, b.startErr
	}
	return nil, errors.New("concord connection unavailable")
}

func (b *ConcordBridge) spawnAndHandshake() error {
	bin, err := resolveConcordBinary(b.binPath)
	if err != nil {
		return err
	}

	var tokenBytes [16]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes[:])

	sockPath := filepath.Join(os.TempDir(), fmt.Sprintf("flclash-web-concord-%d-%d.sock", os.Getpid(), time.Now().UnixNano()))
	_ = os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return fmt.Errorf("listen unix socket %s: %w", sockPath, err)
	}
	defer func() {
		_ = ln.Close()
		_ = os.Remove(sockPath)
	}()

	cmd := exec.Command(bin, sockPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("concord stdin pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("concord stderr pipe: %w", err)
	}
	cmd.Stdout = io.Discard

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start concord (%s): %w", bin, err)
	}

	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			log.Printf("[concord] %s", scanner.Text())
		}
	}()

	if _, err := io.WriteString(stdin, token+"\n"); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("write concord token: %w", err)
	}
	_ = stdin.Close()

	if uln, ok := ln.(*net.UnixListener); ok {
		_ = uln.SetDeadline(time.Now().Add(15 * time.Second))
	}
	conn, err := ln.Accept()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("accept concord ipc: %w", err)
	}

	if err := performResponderHandshake(conn, token); err != nil {
		_ = conn.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("concord ipc handshake: %w", err)
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		_ = conn.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return errors.New("concord bridge closed during startup")
	}
	b.conn = conn
	b.cmd = cmd
	b.sockPath = sockPath
	b.mu.Unlock()

	log.Printf("[FlClash-web] Connected to Concord core (pid=%d, bin=%s)", cmd.Process.Pid, bin)

	go func() {
		waitErr := cmd.Wait()
		log.Printf("[FlClash-web] Concord core exited (pid=%d, err=%v)", cmd.Process.Pid, waitErr)
		b.onCoreLost(conn)
	}()

	go b.readLoop(conn)
	return nil
}

func (b *ConcordBridge) onCoreLost(lost net.Conn) {
	b.mu.Lock()
	if b.conn != lost {
		b.mu.Unlock()
		return
	}
	b.conn = nil
	b.cmd = nil
	b.readyCh = nil
	b.running.Store(false)
	b.startTimeMs.Store(0)
	b.pending = make(map[int64]pendingCall)
	b.subs = make(map[int64]subOwner)
	clients := make([]*bridgeClient, 0, len(b.clients))
	for c := range b.clients {
		clients = append(clients, c)
	}
	b.mu.Unlock()

	_ = lost.Close()
	// Close connected WebSocket clients so browser tabs cleanly reconnect to a fresh Concord process.
	for _, c := range clients {
		_ = c.sink.Close()
	}
}

func (b *ConcordBridge) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	conn := b.conn
	cmd := b.cmd
	b.conn = nil
	b.cmd = nil
	clients := make([]*bridgeClient, 0, len(b.clients))
	for c := range b.clients {
		clients = append(clients, c)
	}
	cancel := b.autoStartCancel
	b.autoStartCancel = nil
	b.externalClients = 0
	b.clients = make(map[*bridgeClient]struct{})
	b.pending = make(map[int64]pendingCall)
	b.subs = make(map[int64]subOwner)
	b.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	for _, c := range clients {
		_ = c.sink.Close()
	}
	if conn != nil {
		_ = conn.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
}

func (b *ConcordBridge) RegisterClient(sink ClientSink) *bridgeClient {
	c := &bridgeClient{
		sink:      sink,
		reqMap:    make(map[int64]int64),
		subReqMap: make(map[int64]int64),
		subs:      make(map[int64]int64),
	}
	b.mu.Lock()
	b.clients[c] = struct{}{}
	b.externalClients++
	cancel := b.autoStartCancel
	b.autoStartCancel = nil
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return c
}

func (b *ConcordBridge) registerInternalClient(sink ClientSink) *bridgeClient {
	c := &bridgeClient{
		sink:      sink,
		internal:  true,
		reqMap:    make(map[int64]int64),
		subReqMap: make(map[int64]int64),
		subs:      make(map[int64]int64),
	}
	b.mu.Lock()
	b.clients[c] = struct{}{}
	b.mu.Unlock()
	return c
}

func (b *ConcordBridge) beginAutoStart() (context.Context, func(), bool) {
	b.mu.Lock()
	if b.closed || b.externalClients > 0 || b.running.Load() || b.autoStartCancel != nil {
		b.mu.Unlock()
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.autoStartGen++
	gen := b.autoStartGen
	b.autoStartCancel = cancel
	b.mu.Unlock()

	finish := func() {
		cancel()
		b.mu.Lock()
		if b.autoStartGen == gen {
			b.autoStartCancel = nil
		}
		b.mu.Unlock()
	}
	return ctx, finish, true
}

func (b *ConcordBridge) UnregisterClient(c *bridgeClient) {
	b.mu.Lock()
	if _, exists := b.clients[c]; exists {
		delete(b.clients, c)
		if !c.internal && b.externalClients > 0 {
			b.externalClients--
		}
	}

	var toCancel []int64
	for subID, upstreamReqID := range c.subs {
		delete(b.subs, subID)
		toCancel = append(toCancel, upstreamReqID)
	}
	for _, upstreamID := range c.reqMap {
		if _, ok := b.pending[upstreamID]; ok {
			delete(b.pending, upstreamID)
			toCancel = append(toCancel, upstreamID)
		}
	}
	c.subs = nil
	c.reqMap = nil
	c.subReqMap = nil
	conn := b.conn
	b.mu.Unlock()

	if conn == nil || len(toCancel) == 0 {
		return
	}
	for _, id := range toCancel {
		cancelFrame := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","method":"$/cancel","params":{"id":%d}}`, id))
		_ = b.writeFrame(conn, cancelFrame)
	}
}

func (b *ConcordBridge) HandleClientFrame(c *bridgeClient, raw []byte) error {
	conn, err := b.ensureConnected()
	if err != nil {
		return err
	}

	rewritten := rewriteVirtualPathsInJSON(raw, b.dataDir)

	var env struct {
		ID     *int64          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(rewritten, &env); err != nil {
		return fmt.Errorf("invalid json-rpc frame: %w", err)
	}

	// Notification (no id)
	if env.ID == nil {
		switch env.Method {
		case "$/cancel":
			var p struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(env.Params, &p); err != nil {
				return nil
			}
			b.mu.Lock()
			upstreamID, ok := c.reqMap[p.ID]
			if ok {
				delete(c.reqMap, p.ID)
			} else if subUpID, subOk := c.subReqMap[p.ID]; subOk {
				upstreamID = subUpID
				ok = true
				delete(c.subReqMap, p.ID)
				for subID, upReq := range c.subs {
					if upReq == subUpID {
						delete(c.subs, subID)
						delete(b.subs, subID)
						break
					}
				}
			}
			b.mu.Unlock()
			if !ok {
				return nil
			}
			frame := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","method":"$/cancel","params":{"id":%d}}`, upstreamID))
			return b.writeFrame(conn, frame)
		case "$/credit":
			return b.writeFrame(conn, rewritten)
		default:
			return b.writeFrame(conn, rewritten)
		}
	}

	origID := *env.ID
	if env.Method == "core.shutdown" || env.Method == "shutdown" {
		// Keep Concord alive across browser tab resets/closes.
		resp := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{}}`, origID))
		return c.sink.SendText(resp)
	}

	// Track TUN device names from config.apply / config.patch so /api/fs/interfaces
	// detects custom TUN devices accurately.
	if env.Method == "config.apply" || env.Method == "config.patch" {
		b.observeTunDevice(env.Params)
	}

	upstreamID := b.nextUpstreamID.Add(1)
	b.mu.Lock()
	b.pending[upstreamID] = pendingCall{
		client: c,
		origID: origID,
		method: env.Method,
	}
	c.reqMap[origID] = upstreamID
	b.mu.Unlock()

	outFrame := buildJSONRPCRequest(upstreamID, env.Method, env.Params)
	if err := b.writeFrame(conn, outFrame); err != nil {
		b.mu.Lock()
		delete(b.pending, upstreamID)
		delete(c.reqMap, origID)
		b.mu.Unlock()
		return err
	}
	return nil
}

func (b *ConcordBridge) observeTunDevice(params json.RawMessage) {
	if len(params) == 0 {
		return
	}
	var p struct {
		Tun *struct {
			Device string `json:"device"`
		} `json:"tun"`
		Overlay *struct {
			Tun *struct {
				Device string `json:"device"`
			} `json:"tun"`
		} `json:"overlay"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	if p.Tun != nil && strings.TrimSpace(p.Tun.Device) != "" {
		b.trackedTunDevice.Store(strings.TrimSpace(p.Tun.Device))
	} else if p.Overlay != nil && p.Overlay.Tun != nil && strings.TrimSpace(p.Overlay.Tun.Device) != "" {
		b.trackedTunDevice.Store(strings.TrimSpace(p.Overlay.Tun.Device))
	}
}

func (b *ConcordBridge) observeEngineStateText(frame []byte) {
	if bytes.Contains(frame, []byte(`"state":"running"`)) {
		b.running.Store(true)
		if b.startTimeMs.Load() == 0 {
			b.startTimeMs.Store(time.Now().UnixMilli())
		}
	} else if bytes.Contains(frame, []byte(`"state":"configured"`)) ||
		bytes.Contains(frame, []byte(`"state":"initialized"`)) ||
		bytes.Contains(frame, []byte(`"state":"created"`)) ||
		bytes.Contains(frame, []byte(`"state":"failed"`)) {
		b.running.Store(false)
		b.startTimeMs.Store(0)
	}
}

func (b *ConcordBridge) readLoop(conn net.Conn) {
	defer b.onCoreLost(conn)
	for {
		frame, err := readIPCFrame(conn)
		if err != nil {
			return
		}
		b.dispatchUpstreamFrame(frame)
	}
}

func (b *ConcordBridge) dispatchUpstreamFrame(frame []byte) {
	// Fast path 1: server response starting with {"jsonrpc":"2.0","id":<N>,
	if upstreamID, restStart, ok := parseResponseIDPrefix(frame); ok {
		b.handleUpstreamResponse(upstreamID, restStart, frame)
		return
	}

	// Fast path 2: server stream notification {"jsonrpc":"2.0","method":"$/event","params":{"sub":<S>,...}}
	if subID, ok := extractEventSubID(frame); ok {
		b.handleUpstreamEvent(subID, frame)
		return
	}

	// Fallback: parse top-level JSON to distinguish response vs event.
	var probe struct {
		ID     *int64          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(frame, &probe); err != nil {
		return
	}
	if probe.ID != nil {
		b.handleUpstreamResponse(*probe.ID, -1, frame)
		return
	}
	if probe.Method == "$/event" {
		var ep struct {
			Sub int64 `json:"sub"`
		}
		if err := json.Unmarshal(probe.Params, &ep); err == nil && ep.Sub > 0 {
			b.handleUpstreamEvent(ep.Sub, frame)
		}
	}
}

func (b *ConcordBridge) handleUpstreamResponse(upstreamID int64, restStart int, frame []byte) {
	b.mu.Lock()
	call, ok := b.pending[upstreamID]
	if ok {
		delete(b.pending, upstreamID)
		delete(call.client.reqMap, call.origID)
	}
	b.mu.Unlock()
	if !ok {
		return
	}

	// Track engine running state on engine.start / engine.stop / engine.state.
	isError := bytes.Contains(frame[:minInt(len(frame), 128)], []byte(`"error":`))
	if !isError {
		switch call.method {
		case "engine.start":
			b.running.Store(true)
			if b.startTimeMs.Load() == 0 {
				b.startTimeMs.Store(time.Now().UnixMilli())
			}
		case "engine.stop":
			b.running.Store(false)
			b.startTimeMs.Store(0)
		case "engine.state":
			b.observeEngineStateText(frame)
		}
	}

	// If this response opened a watch subscription, record subID -> client ownership.
	if !isError {
		if subID, hasSub := extractOpenedSubID(frame, restStart); hasSub {
			b.mu.Lock()
			if _, alive := b.clients[call.client]; alive {
				b.subs[subID] = subOwner{
					client:     call.client,
					origReqID:  call.origID,
					upstreamID: upstreamID,
					method:     call.method,
				}
				call.client.subs[subID] = upstreamID
				call.client.subReqMap[call.origID] = upstreamID
			}
			b.mu.Unlock()
		}
	}

	out := rewriteResponseIDPreservingTail(frame, restStart, call.origID)
	out = rewriteRealPathsInJSON(out, b.dataDir)
	_ = call.client.sink.SendText(out)
}

func (b *ConcordBridge) handleUpstreamEvent(subID int64, frame []byte) {
	b.mu.Lock()
	owner, ok := b.subs[subID]
	if ok {
		header := frame[:minInt(len(frame), 256)]
		if bytes.Contains(header, []byte(`"end":true`)) || bytes.Contains(header, []byte(`"resync":true`)) {
			delete(b.subs, subID)
			delete(owner.client.subs, subID)
		}
	}
	b.mu.Unlock()
	if !ok {
		return
	}
	if owner.method == "engine.state" {
		b.observeEngineStateText(frame)
	}
	out := rewriteRealPathsInJSON(frame, b.dataDir)
	_ = owner.client.sink.SendText(out)
}

func (b *ConcordBridge) writeFrame(conn net.Conn, payload []byte) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return writeIPCFrame(conn, payload)
}

// --- concord-ipc/1 Framing & Handshake Helpers ---

func writeIPCFrame(w io.Writer, payload []byte) error {
	if len(payload) > concordMaxFrameSize {
		return fmt.Errorf("ipc frame too large: %d", len(payload))
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(payload)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	if len(payload) == 0 {
		return nil
	}
	_, err := w.Write(payload)
	return err
}

func readIPCFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint32(header[:])
	if size > concordMaxFrameSize {
		return nil, fmt.Errorf("ipc frame exceeds limit: %d", size)
	}
	buf := make([]byte, size)
	if size == 0 {
		return buf, nil
	}
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func concordProof(token string, role byte, initiatorNonce, responderNonce []byte) []byte {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte(concordIPCLabel))
	mac.Write([]byte{role})
	mac.Write(initiatorNonce)
	mac.Write(responderNonce)
	return mac.Sum(nil)
}

func performResponderHandshake(conn net.Conn, token string) error {
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()

	initiatorNonce, err := readIPCFrame(conn)
	if err != nil {
		return fmt.Errorf("read initiator nonce: %w", err)
	}
	if len(initiatorNonce) != concordNonceLen {
		return fmt.Errorf("unexpected initiator nonce length: %d", len(initiatorNonce))
	}

	responderNonce := make([]byte, concordNonceLen)
	if _, err := rand.Read(responderNonce); err != nil {
		return fmt.Errorf("generate responder nonce: %w", err)
	}
	respProof := concordProof(token, concordRoleResp, initiatorNonce, responderNonce)
	reply := make([]byte, 0, concordNonceLen+concordProofLen)
	reply = append(reply, responderNonce...)
	reply = append(reply, respProof...)
	if err := writeIPCFrame(conn, reply); err != nil {
		return fmt.Errorf("write responder proof: %w", err)
	}

	initProof, err := readIPCFrame(conn)
	if err != nil {
		return fmt.Errorf("read initiator proof: %w", err)
	}
	expected := concordProof(token, concordRoleInit, initiatorNonce, responderNonce)
	if !hmac.Equal(initProof, expected) {
		return errors.New("initiator proof mismatch")
	}
	return nil
}

// --- JSON-RPC Byte-Preserving Helpers ---

func buildJSONRPCRequest(id int64, method string, params json.RawMessage) []byte {
	methodJSON, _ := json.Marshal(method)
	var buf bytes.Buffer
	buf.Grow(48 + len(methodJSON) + len(params))
	buf.WriteString(`{"jsonrpc":"2.0","id":`)
	buf.WriteString(strconv.FormatInt(id, 10))
	buf.WriteString(`,"method":`)
	buf.Write(methodJSON)
	if len(bytes.TrimSpace(params)) > 0 {
		buf.WriteString(`,"params":`)
		buf.Write(params)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

// parseResponseIDPrefix parses {"jsonrpc":"2.0","id":<digits> and returns
// (id, indexOfByteAfterDigits, true).
func parseResponseIDPrefix(frame []byte) (int64, int, bool) {
	if !bytes.HasPrefix(frame, jsonrpcRespPrefix) {
		return 0, 0, false
	}
	pos := len(jsonrpcRespPrefix)
	start := pos
	var id int64
	for pos < len(frame) && frame[pos] >= '0' && frame[pos] <= '9' {
		id = id*10 + int64(frame[pos]-'0')
		pos++
	}
	if pos == start || pos >= len(frame) || (frame[pos] != ',' && frame[pos] != '}') {
		return 0, 0, false
	}
	return id, pos, true
}

// rewriteResponseIDPreservingTail replaces ONLY the leading id digits so the
// remainder (notably ,"result":{"sub":<S>,"snapshot":...}) stays byte-for-byte
// identical for FlClash's fast snapshot decoder (_readEncodedOpen).
func rewriteResponseIDPreservingTail(frame []byte, restStart int, origID int64) []byte {
	if restStart > 0 && restStart < len(frame) {
		idStr := strconv.FormatInt(origID, 10)
		out := make([]byte, 0, len(jsonrpcRespPrefix)+len(idStr)+len(frame)-restStart)
		out = append(out, jsonrpcRespPrefix...)
		out = append(out, idStr...)
		out = append(out, frame[restStart:]...)
		return out
	}
	// Fallback for non-canonical JSON formatting.
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(frame, &obj); err != nil {
		return frame
	}
	var buf bytes.Buffer
	buf.WriteString(`{"jsonrpc":"2.0","id":`)
	buf.WriteString(strconv.FormatInt(origID, 10))
	if res, ok := obj["result"]; ok {
		buf.WriteString(`,"result":`)
		buf.Write(res)
	}
	if errVal, ok := obj["error"]; ok {
		buf.WriteString(`,"error":`)
		buf.Write(errVal)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func extractOpenedSubID(frame []byte, restStart int) (int64, bool) {
	if restStart > 0 && restStart+len(openedSubMarker) < len(frame) &&
		bytes.HasPrefix(frame[restStart:], openedSubMarker) {
		pos := restStart + len(openedSubMarker)
		start := pos
		var sub int64
		for pos < len(frame) && frame[pos] >= '0' && frame[pos] <= '9' {
			sub = sub*10 + int64(frame[pos]-'0')
			pos++
		}
		if pos > start && sub > 0 {
			return sub, true
		}
	}
	header := frame[:minInt(len(frame), 256)]
	if !bytes.Contains(header, subKeyMarker) {
		return 0, false
	}
	var probe struct {
		Result struct {
			Sub int64 `json:"sub"`
		} `json:"result"`
	}
	if err := json.Unmarshal(frame, &probe); err == nil && probe.Result.Sub > 0 {
		return probe.Result.Sub, true
	}
	return 0, false
}

func extractEventSubID(frame []byte) (int64, bool) {
	limit := minInt(len(frame), 256)
	head := frame[:limit]
	methodPos := bytes.Index(head, eventMethodMarker)
	if methodPos < 0 {
		return 0, false
	}
	searchEnd := limit
	if dataPos := bytes.Index(head[methodPos:], dataKeyMarker); dataPos >= 0 {
		searchEnd = methodPos + dataPos
	}
	subKeyPos := bytes.Index(head[:searchEnd], subKeyMarker)
	if subKeyPos < 0 {
		return 0, false
	}
	pos := subKeyPos + len(subKeyMarker)
	for pos < searchEnd && isJSONSpace(head[pos]) {
		pos++
	}
	if pos >= searchEnd || head[pos] != ':' {
		return 0, false
	}
	pos++
	for pos < searchEnd && isJSONSpace(head[pos]) {
		pos++
	}
	start := pos
	var sub int64
	for pos < searchEnd && head[pos] >= '0' && head[pos] <= '9' {
		sub = sub*10 + int64(head[pos]-'0')
		pos++
	}
	if pos == start || sub <= 0 {
		return 0, false
	}
	return sub, true
}

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func rewriteVirtualPathsInJSON(raw []byte, dataDir string) []byte {
	if len(raw) == 0 || dataDir == "" {
		return raw
	}
	needsTmp := bytes.Contains(raw, []byte(`/tmp`))
	needsData := dataDir != "/data" && bytes.Contains(raw, []byte(`/data`))
	if !needsTmp && !needsData {
		return raw
	}
	str := string(raw)
	if needsTmp {
		tmpDir := filepath.ToSlash(filepath.Join(dataDir, ".tmp"))
		if escapedTmpDir, err := json.Marshal(tmpDir); err == nil && len(escapedTmpDir) >= 2 {
			tmpRepl := string(escapedTmpDir[1 : len(escapedTmpDir)-1])
			str = strings.ReplaceAll(str, `/tmp/`, tmpRepl+`/`)
			str = strings.ReplaceAll(str, `"/tmp"`, `"`+tmpRepl+`"`)
		}
	}
	if needsData {
		dataDirSlash := filepath.ToSlash(dataDir)
		if escapedDataDir, err := json.Marshal(dataDirSlash); err == nil && len(escapedDataDir) >= 2 {
			dataRepl := string(escapedDataDir[1 : len(escapedDataDir)-1])
			str = strings.ReplaceAll(str, `/data/`, dataRepl+`/`)
			str = strings.ReplaceAll(str, `"/data"`, `"`+dataRepl+`"`)
		}
	}
	return []byte(str)
}

func rewriteRealPathsInJSON(raw []byte, dataDir string) []byte {
	if len(raw) == 0 || dataDir == "" {
		return raw
	}
	tmpDir := filepath.ToSlash(filepath.Join(dataDir, ".tmp"))
	needsTmp := bytes.Contains(raw, []byte(tmpDir))
	needsData := dataDir != "/data" && bytes.Contains(raw, []byte(filepath.ToSlash(dataDir)))
	if !needsTmp && !needsData {
		return raw
	}
	str := string(raw)
	if needsTmp {
		if escapedTmpDir, err := json.Marshal(tmpDir); err == nil && len(escapedTmpDir) >= 2 {
			tmpEsc := string(escapedTmpDir[1 : len(escapedTmpDir)-1])
			str = strings.ReplaceAll(str, tmpEsc+`/`, `/tmp/`)
			str = strings.ReplaceAll(str, `"`+tmpEsc+`"`, `"/tmp"`)
		}
	}
	if needsData {
		dataDirSlash := filepath.ToSlash(dataDir)
		if escapedDataDir, err := json.Marshal(dataDirSlash); err == nil && len(escapedDataDir) >= 2 {
			dataEsc := string(escapedDataDir[1 : len(escapedDataDir)-1])
			str = strings.ReplaceAll(str, dataEsc+`/`, `/data/`)
			str = strings.ReplaceAll(str, `"`+dataEsc+`"`, `"/data"`)
		}
	}
	return []byte(str)
}
