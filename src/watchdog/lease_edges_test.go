// HYDRA-UMC-NODE-HEALING - watchdog package: lease_edges_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// Edge cases and failures of the lease client: defaults, answers that are not a grant, a lost
// connection while holding it, and the proof it adds to a request.
package watchdog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type leaseLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *leaseLog) printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, strings.TrimSpace(format))
}

func (l *leaseLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.lines)
}

func answering(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestLeaseDefaultsWhenNothingIsConfigured(t *testing.T) {
	lease := &Lease{Cell: "cell-a", Holder: "healer-1"}
	if lease.ttl() != DefaultLeaseTTL {
		t.Fatalf("ttl = %v, want the default %v", lease.ttl(), DefaultLeaseTTL)
	}
	if lease.client() == nil || lease.client().Timeout != defaultRecoveryTimeout {
		t.Fatalf("the default client must carry the recovery timeout")
	}
	lease.TTL = 4 * time.Second
	own := &http.Client{Timeout: time.Second}
	lease.Client = own
	if lease.ttl() != 4*time.Second || lease.client() != own {
		t.Fatalf("configured values must win over the defaults")
	}
	if lease.Name() != LeasePrefix+"cell-a" {
		t.Fatalf("name = %q", lease.Name())
	}
}

func TestLeaseApplyAddsNoProofUntilItIsHeld(t *testing.T) {
	lease := &Lease{Cell: "cell-a", Holder: "healer-1"}
	request, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/recover", nil)
	if lease.Apply(request) {
		t.Fatal("a watchdog that does not hold the lease must not claim it")
	}
	if request.Header.Get("X-Healer-Token") != "" || request.Header.Get("X-Healer-Lease") != "" {
		t.Fatalf("no header may be set without the lease: %v", request.Header)
	}
	lease.setHeld(true, 42)
	if !lease.Apply(request) {
		t.Fatal("a holder must be able to prove it")
	}
	if request.Header.Get("X-Healer-Token") != "42" || request.Header.Get("X-Healer-Id") != "healer-1" ||
		request.Header.Get("X-Healer-Lease") != "healer-of-cell-a" {
		t.Fatalf("wrong proof: %v", request.Header)
	}
}

func TestLeaseStepRefusesAnythingThatIsNotAGrant(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{
		{"conflict", http.StatusConflict, `{"token":7}`},
		{"server error", http.StatusInternalServerError, ""},
		{"not json", http.StatusOK, "granted"},
		{"empty object", http.StatusOK, "{}"},
		{"zero token", http.StatusOK, `{"token":0}`},
		{"negative token", http.StatusOK, `{"token":-3}`},
		{"token as text", http.StatusOK, `{"token":"7"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := answering(c.status, c.body)
			defer server.Close()
			lease := &Lease{BaseURL: server.URL, Cell: "cell-a", Holder: "healer-1", Printf: (&leaseLog{}).printf}
			lease.Step(context.Background())
			if lease.Held() {
				t.Fatalf("%d %q must not make this watchdog the holder", c.status, c.body)
			}
		})
	}
}

func TestLeaseStepKeepsTheGrantAndSendsTheBearerToken(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.EscapedPath()+"|"+r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"token":9}`))
	}))
	defer server.Close()
	log := &leaseLog{}
	lease := &Lease{BaseURL: server.URL + "/", Token: "secret-token", Cell: "cell a", Holder: "healer-1", Printf: log.printf}
	lease.Step(context.Background())
	lease.Step(context.Background())
	if !lease.Held() {
		t.Fatal("two grants in a row must leave the lease held")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "/leases/healer-of-cell%20a/acquire|Bearer secret-token" ||
		seen[1] != "/leases/healer-of-cell%20a/renew|Bearer secret-token" {
		t.Fatalf("the first step acquires and the second renews, got %v", seen)
	}
	if log.count() != 1 {
		t.Fatalf("only the change of state is announced, got %d lines", log.count())
	}
}

func TestLeaseLostConnectionDropsItAndSaysSoOnce(t *testing.T) {
	server := answering(http.StatusOK, `{"token":5}`)
	log := &leaseLog{}
	lease := &Lease{BaseURL: server.URL, Cell: "cell-a", Holder: "healer-1", Printf: log.printf}
	lease.Step(context.Background())
	if !lease.Held() {
		t.Fatal("the grant was not taken")
	}
	server.Close()
	lease.Step(context.Background())
	if lease.Held() {
		t.Fatal("a lease that cannot be renewed must not be counted on")
	}
	before := log.count()
	lease.Step(context.Background())
	if log.count() != before+1 {
		t.Fatalf("an unreachable orchestrator is reported once per step and a state that did not change is not announced again: %d -> %d", before, log.count())
	}
}

func TestLeaseStepStaysSilentWhenTheContextWasCancelled(t *testing.T) {
	server := answering(http.StatusOK, `{"token":5}`)
	defer server.Close()
	log := &leaseLog{}
	lease := &Lease{BaseURL: server.URL, Cell: "cell-a", Holder: "healer-1", Printf: log.printf}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lease.Step(ctx)
	if lease.Held() || log.count() != 0 {
		t.Fatalf("a step that was cancelled is not a failure to report: held=%v lines=%d", lease.Held(), log.count())
	}
}

func TestLeaseReleaseWithoutTheLeaseAsksNothing(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
	}))
	defer server.Close()
	lease := &Lease{BaseURL: server.URL, Cell: "cell-a", Holder: "healer-1", Printf: (&leaseLog{}).printf}
	lease.Release()
	mu.Lock()
	defer mu.Unlock()
	if calls != 0 {
		t.Fatalf("a watchdog that holds nothing has nothing to give up, got %d calls", calls)
	}
}

func TestLeaseRunWithAShortTTLStillWaitsAtLeastOneTenthOfASecond(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		_, _ = w.Write([]byte(`{"token":3}`))
	}))
	defer server.Close()
	lease := &Lease{BaseURL: server.URL, Cell: "cell-a", Holder: "healer-1", TTL: 3 * time.Millisecond, Printf: (&leaseLog{}).printf}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() {
		lease.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop with its context")
	}
	mu.Lock()
	defer mu.Unlock()
	// one step at the start, a few ticks of 100 ms and the release at the end: never a call per millisecond
	if calls < 2 || calls > 8 {
		t.Fatalf("the renewal interval must not fall under 100 ms, got %d calls in 350 ms", calls)
	}
	if lease.Held() {
		t.Fatal("the lease must be given up when the context ends")
	}
}
