package server

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

const snapshotHeader = "X-FlClash-Snapshot"

// Pages load the entire SQLite image and later replace it. A cookie would
// be shared across tabs, so issue a separate ticket with each snapshot.
// Rotate the generation on every change (including repeat writes from the
// same page). Only the writer can keep using its original ticket. A restart
// creates a fresh generation. No per-tab state needs to be retained.
type snapshotGuard struct {
	sync.Mutex
	generation string
	writer     string
}

func (g *snapshotGuard) ticket() string {
	if g.generation == "" {
		g.generation = rand.Text()
	}
	return g.generation + "." + rand.Text()
}

func (g *snapshotGuard) current(ticket string) bool {
	return ticket != "" && (ticket == g.writer || (g.generation != "" && strings.HasPrefix(ticket, g.generation+".")))
}

func (g *snapshotGuard) advance(ticket string) {
	g.generation = rand.Text()
	g.writer = ticket
}

// Call after reading request bodies. Keep the lock across the actual file
// mutation so two concurrent requests cannot both win the version check.
func (g *snapshotGuard) begin(w http.ResponseWriter, r *http.Request) bool {
	g.Lock()
	t := r.Header.Get(snapshotHeader)
	if g.current(t) {
		return true
	}
	g.Unlock()
	code := http.StatusConflict
	if t == "" {
		code = http.StatusPreconditionRequired
	}
	http.Error(w, "Configuration changed. Reload FlClash before saving.", code)
	return false
}

// The core can persist accepted.json independently of SQLite. Check the
// page again on each apply, even for sockets opened before a newer save.
func (s *WebServer) forwardPageFrame(ticket string, bc *bridgeClient, msg []byte) error {
	var req struct {
		Method string          `json:"method"`
		ID     json.RawMessage `json:"id"`
	}
	if json.Unmarshal(msg, &req) == nil && (req.Method == "config.apply" || req.Method == "config.patch") {
		s.guard.Lock()
		defer s.guard.Unlock()
		if !s.guard.current(ticket) {
			out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32049, "message": "Configuration changed. Reload FlClash before saving."}})
			return bc.sink.SendText(out)
		}
		s.guard.advance(ticket)
	}
	return s.bridge.HandleClientFrame(bc, msg)
}
