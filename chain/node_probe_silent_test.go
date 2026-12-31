package chain

import (
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dolfly/core/chain"

	xlogger "github.com/dolfly/x/logger"
	xs "github.com/dolfly/x/selector"
)

// silentHTTPMux is a controllable HTTP endpoint. While silent it accepts the
// connection, consumes the request, and then holds the connection open without
// ever responding — the DO-819/DO-851 "handshake ok, data plane dead" shape.
type silentHTTPMux struct {
	silent atomic.Bool
	open   atomic.Int64
}

func (m *silentHTTPMux) serve(conn net.Conn) {
	m.open.Add(1)
	defer func() { conn.Close(); m.open.Add(-1) }()
	buf := make([]byte, 1024)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _ = conn.Read(buf) // consume the probe request
	if !m.silent.Load() {
		_, _ = conn.Write([]byte("HTTP/1.1 204 No Content\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return
	}
	// Silent mode: hold the conn until the peer (probe) gives up and closes.
	_ = conn.SetReadDeadline(time.Time{})
	for {
		if _, err := conn.Read(buf); err != nil {
			return
		}
	}
}

// TestNodeProbeHTTPSilentDead is the DO-851 acceptance-level regression for the
// missing probe read deadline: against a silent-dead node the probe must fail
// within the configured timeout on every cycle (loop must not wedge), the node
// must become ineligible for selection, and it must be reinstated after it
// recovers. Before the fix, the first probe blocked forever in ReadResponse and
// this test fails at the wedge check (no result ever recorded).
func TestNodeProbeHTTPSilentDead(t *testing.T) {
	mux := &silentHTTPMux{}
	mux.silent.Store(true)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go mux.serve(conn)
		}
	}()

	addr := l.Addr().String()
	tr := &testTransport{dialer: &net.Dialer{Timeout: 2 * time.Second}}
	node := chain.NewNode("test-silent", addr, chain.TransportNodeOption(tr))

	cfg := &chain.ProbeConfig{
		Type:           chain.ProbeTypeHTTP,
		Addr:           addr,
		Interval:       100 * time.Millisecond,
		Timeout:        300 * time.Millisecond,
		ExpectedStatus: 204,
	}
	StartNodeProbe(node, cfg, xlogger.Nop())
	defer node.Close()

	// Phase 1: silent data plane — every probe cycle must fail, not wedge.
	deadline := time.Now().Add(3 * time.Second)
	var pr *chain.ProbeResult
	for time.Now().Before(deadline) {
		if pr = node.ProbeResult(); pr != nil && !pr.Success {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pr == nil || pr.Success {
		t.Fatalf("expected probe failure for silent-dead node, got %+v", pr)
	}
	if !strings.Contains(strings.ToLower(pr.Error), "timeout") {
		t.Fatalf("expected timeout error for silent-dead node, got %q", pr.Error)
	}

	// Loop alive: results keep being recorded (a wedged loop freezes the
	// timestamp after the first probe — the pre-fix behavior).
	prev := pr.Timestamp
	time.Sleep(900 * time.Millisecond) // ~2 cycles at 100ms interval + 300ms timeout
	if pr = node.ProbeResult(); pr == nil || !pr.Timestamp.After(prev) {
		t.Fatalf("probe loop appears wedged: prev=%v now=%+v", prev, pr)
	}

	// Marked failed: the node must be ineligible for selection (maxFails=2).
	if !xs.IsFailed(node, 2, 30*time.Second) {
		t.Fatal("expected node marked failed after repeated silent-dead probes")
	}

	// No connection pile-up: at most one in-flight probe conn per cycle.
	if n := mux.open.Load(); n > 2 {
		t.Fatalf("probe connections accumulating: %d open", n)
	}

	// Phase 2: recovery — the node answers again; the marker must reset.
	mux.silent.Store(false)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if pr = node.ProbeResult(); pr != nil && pr.Success {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pr == nil || !pr.Success {
		t.Fatalf("expected probe success after recovery, got %+v", pr)
	}
	if xs.IsFailed(node, 2, 30*time.Second) {
		t.Fatal("expected failed marker reset after node recovery")
	}
}
