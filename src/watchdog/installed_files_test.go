// HYDRA-UMC-NODE-HEALING - watchdog package tests: the files that are installed and the states that reach the broker
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE

package watchdog

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTheUnitTakesAFencingFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "systemd", "hydra-umc-node-healing.service"))
	if err != nil {
		t.Fatal(err)
	}
	unit := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(unit, "\nEnvironmentFile=-/etc/hydra-umc-node-healing/fencing.env\n") {
		t.Error("the unit does not read fencing.env")
	}
	start := unit[strings.Index(unit, "\nExecStart="):]
	if !strings.Contains(strings.SplitN(start[1:], "\n", 2)[0], "$HYDRA_UMC_NODE_HEALING_FENCING_ARGS") {
		t.Error("ExecStart gives no way to pass --fencing-config, so no node can ever be recovered")
	}
}

func TestADamagedSnapshotFileIsSetAsideAndTheWatchdogStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(`{"schema_version":"healing-sna`), 0o600); err != nil {
		t.Fatal(err)
	}
	chain, err := NewSnapshotChain(path)
	if err != nil {
		t.Fatalf("a power cut must not stop the watchdog: %v", err)
	}
	if !strings.Contains(chain.Warning, "damaged-1") {
		t.Errorf("warning = %q", chain.Warning)
	}
	if kept, _ := os.ReadFile(path + ".damaged-1"); !strings.HasPrefix(string(kept), `{"schema_version"`) {
		t.Errorf("the damaged file was not kept: %q", kept)
	}
	if _, err := chain.Append(validSnapshot("a")); err != nil {
		t.Fatal(err)
	}
	if n, err := VerifySnapshots(path); err != nil || n != 1 {
		t.Errorf("verify = %d, %v", n, err)
	}
}

func TestALastLineWithoutItsLineFeedDoesNotSwallowTheNext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	chain, _ := NewSnapshotChain(path)
	if _, err := chain.Append(validSnapshot("a")); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(string(raw), "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := NewSnapshotChain(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.Append(validSnapshot("b")); err != nil {
		t.Fatal(err)
	}
	if n, err := VerifySnapshots(path); err != nil || n != 2 {
		t.Errorf("verify = %d, %v", n, err)
	}
}

// flakyPublisher is a broker that is away until `up` is set.
type flakyPublisher struct {
	mu   sync.Mutex
	up   bool
	sent []string
}

func (p *flakyPublisher) Publish(_ context.Context, _ string, payload []byte, _ bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return errors.New("broker down")
	}
	p.sent = append(p.sent, string(payload))
	return nil
}

func (p *flakyPublisher) delivered() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sent...)
}

func TestTheLatestStateIsPublishedOnceTheBrokerIsBack(t *testing.T) {
	publisher := &flakyPublisher{}
	r := NewEventReactor(enabledConfig("127.0.0.1:1883"), publisher, quietPrintf)
	r.republishOverride = 5 * time.Millisecond
	runReactor(t, r)
	node := Node{Name: "n"}
	r.OnTransition(node, StatusUnknown, StatusHealthy, "")
	r.OnTransition(node, StatusHealthy, StatusUnreachable, "")
	waitFor(t, "both publications to fail", func() bool { return r.Failed() >= 2 })
	publisher.mu.Lock()
	publisher.up = true
	publisher.mu.Unlock()
	waitFor(t, "the state to arrive", func() bool { return len(publisher.delivered()) > 0 })
	time.Sleep(30 * time.Millisecond)
	got := publisher.delivered()
	if len(got) != 1 || !strings.Contains(got[0], `"to":"UNREACHABLE"`) {
		t.Fatalf("delivered %v, want only the latest state", got)
	}
}

func TestTheWatchdogSaysOnlineAndLeavesAWillThatSaysOffline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	var mu sync.Mutex
	var received []byte
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		buf := make([]byte, 4096)
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		mu.Lock()
		received = append(received, buf[:n]...)
		mu.Unlock()
		_, _ = conn.Write([]byte{0x20, 0x02, 0x00, 0x00})
		rest, _ := io.ReadAll(conn)
		mu.Lock()
		received = append(received, rest...)
		mu.Unlock()
	}()
	seen := func() string {
		mu.Lock()
		defer mu.Unlock()
		return string(received)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	target := MQTTTarget{Broker: listener.Addr().String(), ClientID: "c", Timeout: time.Second}
	go func() { defer close(done); target.HoldPresence(ctx, "hydra/health/watchdog/availability", quietPrintf) }()
	waitFor(t, "the CONNECT", func() bool { return len(seen()) > 10 })
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	waitFor(t, "the goodbye", func() bool { return strings.HasSuffix(seen(), "offline\xe0\x00") })
	text := seen()
	if text[9]&0x24 != 0x24 {
		t.Errorf("the CONNECT carries no retained will: flags %#x", text[9])
	}
	if !strings.Contains(text, "online") {
		t.Error("online was never published")
	}
}

func TestTheFencingExampleNamesTheNodeRoutesOfTheServer(t *testing.T) {
	config, err := LoadFencingConfig(filepath.Join("..", "..", "fencing.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if config.HoldURL != "http://127.0.0.1:3000/api/robots/{node}/hold" || config.StatusURL != "http://127.0.0.1:3000/api/robots/{node}/state" {
		t.Errorf("hold %q, state %q: not the routes of HYDRA-UMC-SERVER", config.HoldURL, config.StatusURL)
	}
}
