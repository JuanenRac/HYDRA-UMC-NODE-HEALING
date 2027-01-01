// HYDRA-UMC-NODE-HEALING - watchdog package tests: when a recovery stops, and when it is looked at again
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE

package watchdog

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// scriptedFencer refuses its first `unsafe` calls; `during` runs inside each call.
type scriptedFencer struct {
	calls  atomic.Int32
	unsafe int32
	during func(ctx context.Context)
}

func (f *scriptedFencer) Fence(ctx context.Context, _ Node, _ string, _ time.Duration) FenceResult {
	n := f.calls.Add(1)
	if f.during != nil {
		f.during(ctx)
	}
	if n <= f.unsafe {
		return FenceResult{false, "not confirmed"}
	}
	return FenceResult{true, "confirmed"}
}

func quietPrintf(string, ...any) {}

func TestANodeThatComesBackDuringTheFirstAttemptIsLeftAlone(t *testing.T) {
	server, hits := countingServer(t, 200, `{}`)
	entered := make(chan struct{}, 16)
	fencer := &scriptedFencer{unsafe: 100, during: func(ctx context.Context) {
		entered <- struct{}{}
		<-ctx.Done() // a slow hold: it only ends when the node comes back
	}}
	r := &OrchestratorReactor{
		BaseURL: server.URL, Printf: quietPrintf, Fencer: fencer, RecoveryRetryPolicy: fastRetryPolicy(),
		Policy: RecoveryPolicy{ConfirmAfter: time.Millisecond, RecheckInterval: 5 * time.Millisecond},
	}
	node := Node{Name: "svc"}
	r.OnTransition(node, StatusHealthy, StatusUnreachable, "x")
	<-entered
	r.OnTransition(node, StatusUnreachable, StatusHealthy, "answers again")
	time.Sleep(200 * time.Millisecond)
	if fencer.calls.Load() != 1 || hits.Load() != 0 {
		t.Fatalf("a healthy node was asked to hold %d times and recovered %d times, want 1 and 0", fencer.calls.Load(), hits.Load())
	}
}

func TestARecoveryIsLookedAtAgainAfterTheRetriesRunOut(t *testing.T) {
	server, hits := countingServer(t, 200, `{}`)
	fencer := &scriptedFencer{unsafe: int32(fastRetryPolicy().MaxAttempts) + 2} // a lease that expires late
	r := &OrchestratorReactor{
		BaseURL: server.URL, Printf: quietPrintf, Fencer: fencer, RecoveryRetryPolicy: fastRetryPolicy(),
		Policy: RecoveryPolicy{RecheckInterval: 5 * time.Millisecond},
	}
	r.OnTransition(Node{Name: "svc"}, StatusHealthy, StatusUnreachable, "x")
	waitFor(t, "the recovery after the late confirmation", func() bool { return hits.Load() == 1 })
	time.Sleep(100 * time.Millisecond)
	if hits.Load() != 1 {
		t.Fatalf("a recovery that was done was requested again: %d", hits.Load())
	}
}

func TestASecondFailureInsideTheCooldownIsRecoveredWhenItEnds(t *testing.T) {
	server, hits := countingServer(t, 200, `{}`)
	r := &OrchestratorReactor{
		BaseURL: server.URL, Printf: quietPrintf,
		Policy: RecoveryPolicy{Cooldown: 150 * time.Millisecond, RecheckInterval: 10 * time.Millisecond},
	}
	node := Node{Name: "svc"}
	r.OnTransition(node, StatusHealthy, StatusUnreachable, "x")
	r.OnTransition(node, StatusUnreachable, StatusHealthy, "ok")
	r.OnTransition(node, StatusHealthy, StatusUnreachable, "again")
	if hits.Load() != 1 {
		t.Fatalf("requests inside the cooldown = %d, want 1", hits.Load())
	}
	waitFor(t, "the recovery of the second failure", func() bool { return hits.Load() == 2 })
}

func TestAWatchdogWithoutTheLeaseAsksNothingOfTheRobotsAndRecoversOnceItHasIt(t *testing.T) {
	server, hits := countingServer(t, 200, `{}`)
	fencer := &scriptedFencer{}
	lease := &Lease{BaseURL: server.URL, Cell: "c", Holder: "me", Printf: quietPrintf}
	r := &OrchestratorReactor{
		BaseURL: server.URL, Printf: quietPrintf, Fencer: fencer, Lease: lease,
		Policy: RecoveryPolicy{RecheckInterval: 5 * time.Millisecond},
	}
	r.OnTransition(Node{Name: "svc"}, StatusHealthy, StatusUnreachable, "x")
	time.Sleep(60 * time.Millisecond)
	if fencer.calls.Load() != 0 || hits.Load() != 0 {
		t.Fatalf("a standby watchdog asked the cell %d times and the orchestrator %d times, want 0", fencer.calls.Load(), hits.Load())
	}
	lease.setHeld(true, 7)
	waitFor(t, "the recovery once the lease is held", func() bool { return hits.Load() == 1 })
}

func TestARefusedFencingSpendsNeitherTheCooldownNorTheBudget(t *testing.T) {
	server, hits := countingServer(t, 200, `{}`)
	fencer := &scriptedFencer{unsafe: 1}
	r := &OrchestratorReactor{
		BaseURL: server.URL, Printf: quietPrintf, Fencer: fencer,
		RecoveryRetryPolicy: RetryPolicy{MaxAttempts: 1, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond},
		Policy:              RecoveryPolicy{BudgetMax: 1, BudgetWindow: time.Hour, Cooldown: time.Hour},
	}
	r.OnTransition(Node{Name: "refused"}, StatusHealthy, StatusUnreachable, "x")
	r.OnTransition(Node{Name: "other"}, StatusHealthy, StatusUnreachable, "x")
	if hits.Load() != 1 {
		t.Fatalf("requests = %d, want the confirmed node to get the only place of the budget", hits.Load())
	}
}

func TestANodeThatLeavesTheRegistryIsNotPursued(t *testing.T) {
	fencer := &scriptedFencer{unsafe: 1 << 30}
	r := &OrchestratorReactor{
		BaseURL: "http://127.0.0.1:1", Printf: quietPrintf, Fencer: fencer, RecoveryRetryPolicy: fastRetryPolicy(),
		Policy: RecoveryPolicy{RecheckInterval: 2 * time.Millisecond},
	}
	node := Node{Name: "svc", Address: "127.0.0.1:1"}
	w := NewWatchdog([]Node{node}, MultiReactor{r})
	w.state["svc"] = StatusUnreachable
	w.Reactor.OnTransition(node, StatusHealthy, StatusUnreachable, "x")
	w.SetNodes(nil)
	time.Sleep(30 * time.Millisecond)
	before := fencer.calls.Load()
	time.Sleep(60 * time.Millisecond)
	if fencer.calls.Load() != before {
		t.Fatalf("a removed node is still pursued: %d then %d", before, fencer.calls.Load())
	}
}
