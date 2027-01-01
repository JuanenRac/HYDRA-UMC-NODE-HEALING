// HYDRA-UMC-NODE-HEALING - watchdog package: orchestrator_reactor.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// The real Reactor watchdog.go's own comment already named as the seam
// to fill in "once HYDRA-UMC-ORCHESTRATOR has a real API to call for
// that" - it now does (HYDRA-UMC-ORCHESTRATOR's own server.rs,
// POST /nodes/:node/recover). OrchestratorReactor calls that real HTTP
// endpoint whenever a node transitions INTO StatusUnreachable or
// StatusInvalid - the two classifications that mean this node can no
// longer be trusted to keep running whatever it was assigned, not every
// transition (a Degraded node may still be doing real work; a node
// recovering back to Healthy needs no recovery action at all).
//
// Real, honest coupling this file does not try to paper over: this
// watchdog's own Node.Name (the SERVICE being watched) and Orchestrator's own
// mission-dispatch node names (whatever a caller passed to
// POST /missions/:id/dispatch) are different name spaces. The registry's
// "dispatchNode" says which dispatch node a watched service stands for; this
// reactor does not guess a translation between the two.
package watchdog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// defaultRecoveryTimeout bounds the recovery POST below when no Client is
// given. http.DefaultClient has no timeout at all, so if Orchestrator itself is
// hung - the most likely scenario during a real incident - this call could
// block forever per unhealthy-node transition, leaking a goroutine exactly
// when the system is most compromised.
const defaultRecoveryTimeout = 5 * time.Second

// DefaultRecoveryRetryPolicy bounds this project's own background retry (see
// startBackgroundRetry): up to 5 attempts, starting at 2s and capped at
// 30s, so a briefly-restarting Orchestrator is still reached without
// hammering it, and a genuinely long-term outage stops retrying instead
// of running forever. Reuses RetryPolicy - the same deterministic,
// directly-assertable backoff already used for per-tick node checks -
// rather than inventing a second backoff shape for the same math.
func DefaultRecoveryRetryPolicy() RetryPolicy {
	return RetryPolicy{MaxAttempts: 5, BaseDelay: 2 * time.Second, MaxDelay: 30 * time.Second}
}

// RecoveryPolicy holds the safeguards between "a node looks down" and "its
// missions are requeued". A recovery moves work to another cell while the
// node may still be running it, so it needs more than one failed look.
// The zero value keeps the original behavior (act on the transition at once,
// for any node name) so the type stays easy to drive from tests; main.go sets
// the safe values below explicitly.
type RecoveryPolicy struct {
	// ConfirmAfter is how long a node must stay in its failing state, without
	// any other transition, before recovery is requested. A node that comes
	// back, or changes state again, inside this time is left alone.
	ConfirmAfter time.Duration
	// StartupGrace delays the first recoveries after this process starts: at
	// boot the watched services are often not up yet and every one of them
	// would look down.
	StartupGrace time.Duration
	// Cooldown is the minimum time between two recovery requests for the same node.
	Cooldown time.Duration
	// BudgetMax recovery requests are allowed per BudgetWindow across all
	// nodes; past it the reactor only logs (a circuit breaker for a flapping
	// network that would otherwise requeue everything).
	BudgetMax    int
	BudgetWindow time.Duration
	// RequireDispatchNode makes Node.DispatchNode mandatory: a node without
	// one is only logged, because Node.Name is a service name, not a dispatch node.
	RequireDispatchNode bool
	// RecoverUnhealthy also treats a node that answers but reports itself
	// unhealthy as recoverable; otherwise only UNREACHABLE and INVALID are.
	RecoverUnhealthy bool
	// RecheckInterval is how often a recovery that is still due is looked at again while the node stays down, after the
	// retries ran out or while it is only waiting (fencing by lease time, the cooldown, the budget, the lease of the
	// healer). 0 gives up instead.
	RecheckInterval time.Duration
}

// DefaultRecoveryPolicy is what the binary uses unless a flag overrides it.
func DefaultRecoveryPolicy() RecoveryPolicy {
	return RecoveryPolicy{
		ConfirmAfter:        15 * time.Second,
		StartupGrace:        60 * time.Second,
		Cooldown:            5 * time.Minute,
		BudgetMax:           3,
		BudgetWindow:        10 * time.Minute,
		RequireDispatchNode: true,
		RecoverUnhealthy:    true,
		RecheckInterval:     time.Minute,
	}
}

// OrchestratorReactor wraps LogReactor's own real logging (an operator
// must still see every transition via journalctl regardless of whether
// the HTTP call below succeeds) with a real recovery request to
// HYDRA-UMC-ORCHESTRATOR for the classifications that mean a node's
// in-flight work needs to be requeued elsewhere (see RecoveryPolicy for the
// safeguards in front of that request).
//
// The recovery request is retried in the background, on a bounded schedule
// (see startBackgroundRetry), so an Orchestrator that is briefly down at the
// moment of the transition is still reached. Use `&OrchestratorReactor{...}`
// (a pointer), not a bare value - the pending-retry bookkeeping below needs
// one real, shared instance, the same discipline Watchdog itself already uses
// for its own state map.
type OrchestratorReactor struct {
	// BaseURL is Orchestrator's own HTTP API base, e.g.
	// "http://127.0.0.1:8114" - no trailing slash required.
	BaseURL string
	// Client defaults to a client bounded by defaultRecoveryTimeout, not
	// http.DefaultClient (which has no timeout) - overridable for tests.
	Client *http.Client
	// Token, when set, is sent as "Authorization: Bearer <token>" - an
	// orchestrator started with a token (or on a network address, where it
	// must have one) answers 401 to a recovery request without it.
	Token string
	// Printf defaults to fmt.Printf, same as LogReactor's own default.
	Printf func(format string, args ...any)
	// Record, when set, is the journal: every allowed request is written as a RecoveryEvent line, so Restore can read it back.
	Record func(event string, fields map[string]any) error
	// RecoveryRetryPolicy bounds the background retry below - defaults to
	// DefaultRecoveryRetryPolicy() when left zero-valued.
	RecoveryRetryPolicy RetryPolicy
	// Policy holds the safeguards in front of every recovery request.
	Policy RecoveryPolicy
	// Context, when set, ends every pending and future recovery when it is
	// cancelled (the process is shutting down); nil means context.Background().
	Context context.Context
	// Now defaults to time.Now - overridable for tests.
	Now func() time.Time
	// Lease, when set, is the lease of this healer at the orchestrator: a recovery is requested only while this watchdog holds it, and
	// the request carries the proof. Nil keeps the old behaviour (no lease).
	Lease *Lease
	// Fencer, when set, must confirm that the robots of a node are safe before a recovery is requested for it (fencing.go). When it
	// does not, nothing is requested and the missions stay where they are. Nil keeps the old behaviour (no fencing).
	Fencer Fencer

	requests     atomic.Int64
	fenceRefused atomic.Int64
	fenced       atomic.Int64 // recovery POSTs sent, whatever the answer

	mu         sync.Mutex
	pending    map[string]*pendingRecovery // node name -> its confirmation or recovery under way, if any
	said       map[string]string           // node name -> the last reason logged for holding its recovery back
	startedAt  time.Time
	lastByNode map[string]time.Time
	recent     []time.Time // times of recovery requests inside the budget window
	// failingSince is when each node entered the failing states that ask for a recovery (fencing in "lease" mode needs it).
	failingSince map[string]time.Time
}

func (r *OrchestratorReactor) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *OrchestratorReactor) rootContext() context.Context {
	if r.Context != nil {
		return r.Context
	}
	return context.Background()
}

func (r *OrchestratorReactor) printf(format string, args ...any) {
	printf := r.Printf
	if printf == nil {
		printf = func(format string, args ...any) { fmt.Printf(format, args...) }
	}
	printf(format, args...)
}

// recoverable says whether a transition into status can ask for a recovery.
// A misconfigured health URL (a 3xx/4xx) says nothing about the node, so it
// never does.
func (r *OrchestratorReactor) recoverable(to Status) bool {
	switch to {
	case StatusUnreachable, StatusInvalid:
		return true
	case StatusUnhealthy:
		return r.Policy.RecoverUnhealthy
	}
	return false
}

// pendingRecovery is the one thing under way for a node: the wait before the first request, or the attempts after it.
// Cancelling it ends everything, whichever step it is in.
type pendingRecovery struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (r *OrchestratorReactor) OnTransition(node Node, from, to Status, detail string) {
	// Real logging first, unconditionally - the same visibility
	// LogReactor already provides must never regress just because this
	// reactor also tries something the log-only one didn't.
	LogReactor{Printf: r.Printf}.OnTransition(node, from, to, detail)

	r.mu.Lock()
	if r.startedAt.IsZero() {
		r.startedAt = r.now()
	}
	delete(r.said, node.Name)
	r.mu.Unlock()

	// Any earlier confirmation or background retry for this exact node is no
	// longer relevant to THIS transition: the node recovered on its own, or a
	// fresh failing event should restart the wait. Cancelling first,
	// unconditionally, keeps exactly one pending action per node alive.
	r.cancelPendingLocked(node.Name)

	r.mu.Lock()
	if r.recoverable(to) {
		if r.failingSince == nil {
			r.failingSince = make(map[string]time.Time)
		}
		if _, failing := r.failingSince[node.Name]; !failing {
			r.failingSince[node.Name] = r.now()
		}
	} else {
		delete(r.failingSince, node.Name)
	}
	r.mu.Unlock()

	if !r.recoverable(to) {
		return
	}

	target := node.Name
	if node.DispatchNode != "" {
		target = node.DispatchNode
	} else if r.Policy.RequireDispatchNode {
		r.printf("[node-healing] %s is %s, but it has no \"dispatchNode\" in the registry, so no recovery is requested for it\n", node.Name, to)
		return
	}

	delay := r.Policy.ConfirmAfter
	if r.Policy.StartupGrace > 0 {
		r.mu.Lock()
		remaining := r.startedAt.Add(r.Policy.StartupGrace).Sub(r.now())
		r.mu.Unlock()
		if remaining > delay {
			delay = remaining
		}
	}

	ctx, cancel := context.WithCancel(r.rootContext())
	pending := &pendingRecovery{ctx: ctx, cancel: cancel}
	r.mu.Lock()
	if r.pending == nil {
		r.pending = make(map[string]*pendingRecovery)
	}
	r.pending[node.Name] = pending
	r.mu.Unlock()

	if delay <= 0 {
		r.pursue(pending, node, target)
		return
	}
	r.printf("[node-healing] %s is %s; recovery will be requested only if it is still %s in %s\n", node.Name, to, to, delay.Round(time.Second))
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		r.pursue(pending, node, target)
	}()
}

func (r *OrchestratorReactor) cancelPendingLocked(nodeName string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if pending, ok := r.pending[nodeName]; ok {
		pending.cancel()
		delete(r.pending, nodeName)
	}
}

// Forget ends whatever is pending for a node that is no longer in the registry.
func (r *OrchestratorReactor) Forget(nodeName string) {
	r.cancelPendingLocked(nodeName)
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.failingSince, nodeName)
	delete(r.said, nodeName)
}

// finish releases the bookkeeping of one recovery, unless a newer one has taken its place.
func (r *OrchestratorReactor) finish(nodeName string, pending *pendingRecovery) {
	r.mu.Lock()
	if r.pending[nodeName] == pending {
		delete(r.pending, nodeName)
	}
	r.mu.Unlock()
	pending.cancel()
}

// sayOnce logs a reason for holding a recovery back once per state of the node, so a long outage that is looked at again
// every RecheckInterval does not fill the log with the same line.
func (r *OrchestratorReactor) sayOnce(nodeName, reason, format string, args ...any) {
	r.mu.Lock()
	if r.said[nodeName] == reason {
		r.mu.Unlock()
		return
	}
	if r.said == nil {
		r.said = make(map[string]string)
	}
	r.said[nodeName] = reason
	r.mu.Unlock()
	r.printf(format, args...)
}

// blockedLocked says why the cooldown or the budget forbids a request now ("" when neither does). It spends nothing.
func (r *OrchestratorReactor) blockedLocked(nodeName string, now time.Time) (key, message string) {
	if cooldown := r.Policy.Cooldown; cooldown > 0 {
		if last, ok := r.lastByNode[nodeName]; ok && now.Sub(last) < cooldown {
			return "cooldown", fmt.Sprintf("[node-healing] recovery for %s skipped: the last request was %s ago (cooldown %s)\n", nodeName, now.Sub(last).Round(time.Second), cooldown)
		}
	}
	if r.Policy.BudgetMax > 0 && r.Policy.BudgetWindow > 0 {
		kept := r.recent[:0]
		for _, at := range r.recent {
			if now.Sub(at) < r.Policy.BudgetWindow {
				kept = append(kept, at)
			}
		}
		r.recent = kept
		if len(r.recent) >= r.Policy.BudgetMax {
			return "budget", fmt.Sprintf("[node-healing] recovery for %s skipped: %d requests were already made in the last %s (circuit breaker; only logging until it clears)\n", nodeName, len(r.recent), r.Policy.BudgetWindow)
		}
	}
	return "", ""
}

// mayRecover is the look at the cooldown and the budget before the robots are asked to hold.
func (r *OrchestratorReactor) mayRecover(nodeName string) bool {
	r.mu.Lock()
	key, message := r.blockedLocked(nodeName, r.now())
	r.mu.Unlock()
	if key != "" {
		r.sayOnce(nodeName, key, "%s", message)
		return false
	}
	return true
}

// allowRecovery applies the cooldown and the global budget, and records the
// request when it is allowed.
func (r *OrchestratorReactor) allowRecovery(nodeName string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if key, message := r.blockedLocked(nodeName, now); key != "" {
		r.printf("%s", message)
		return false
	}
	if r.Policy.BudgetMax > 0 && r.Policy.BudgetWindow > 0 {
		r.recent = append(r.recent, now)
	}
	if r.lastByNode == nil {
		r.lastByNode = make(map[string]time.Time)
	}
	r.lastByNode[nodeName] = now
	if r.Record != nil {
		// a journal that cannot be written never stops a recovery
		if err := r.Record(RecoveryEvent, map[string]any{"node": nodeName}); err != nil {
			r.printf("[node-healing] the recovery request for %s could not be journalled: %v\n", nodeName, err)
		}
	}
	return true
}

// recoverNow makes the recovery of a node under a context of the caller (see pursue).
func (r *OrchestratorReactor) recoverNow(ctx context.Context, node Node, target string) {
	child, cancel := context.WithCancel(ctx)
	pending := &pendingRecovery{ctx: child, cancel: cancel}
	r.mu.Lock()
	if r.pending == nil {
		r.pending = make(map[string]*pendingRecovery)
	}
	if old, ok := r.pending[node.Name]; ok {
		old.cancel()
	}
	r.pending[node.Name] = pending
	r.mu.Unlock()
	r.pursue(pending, node, target)
}

// recovery is how far the attempts for one failing node have got.
type recovery struct {
	charged  bool // the cooldown and the budget have been spent: a request has left
	failures int  // attempts that failed for a transient reason
}

// pursue makes the first attempt in the caller's goroutine and, while the node stays down, the following ones in the
// background. Every step runs under the context of this recovery, so a node that comes back ends all of it.
func (r *OrchestratorReactor) pursue(pending *pendingRecovery, node Node, target string) {
	state := &recovery{}
	delay, again := r.step(pending.ctx, node, target, state)
	if !again {
		r.finish(node.Name, pending)
		return
	}
	go func() {
		defer r.finish(node.Name, pending)
		for {
			timer := time.NewTimer(delay)
			select {
			case <-pending.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if delay, again = r.step(pending.ctx, node, target, state); !again {
				return
			}
		}
	}()
}

// step makes one attempt and says when the next one is due. A failed attempt is repeated on the schedule of
// RecoveryRetryPolicy; when that runs out, or the recovery is only waiting (no lease, cooldown, budget), it is looked at
// again every RecheckInterval for as long as the node stays down (0 gives up instead).
func (r *OrchestratorReactor) step(ctx context.Context, node Node, target string, state *recovery) (time.Duration, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	outcome := r.attempt(ctx, node, target, state)
	if ctx.Err() != nil || outcome == recoveryDone || outcome == recoveryRefused {
		return 0, false
	}
	if outcome == recoveryTransient {
		state.failures++
		policy := r.RecoveryRetryPolicy
		if policy == (RetryPolicy{}) {
			policy = DefaultRecoveryRetryPolicy()
		}
		if err := policy.Validate(); err != nil {
			r.printf("[node-healing] invalid RecoveryRetryPolicy, not retrying recovery for %s: %v\n", node.Name, err)
			return 0, false
		}
		if state.failures < policy.MaxAttempts {
			return policy.Backoff(state.failures), true
		}
	}
	if r.Policy.RecheckInterval > 0 {
		return r.Policy.RecheckInterval, true
	}
	return 0, false
}

// FenceRefusals is how many times fencing did not confirm the robots and the recovery was held back.
func (r *OrchestratorReactor) FenceRefusals() int64 { return r.fenceRefused.Load() }

// FenceConfirmations is how many times fencing confirmed the robots and the recovery went on.
func (r *OrchestratorReactor) FenceConfirmations() int64 { return r.fenced.Load() }

// RecoveryRequests is how many recovery requests were sent to the Orchestrator, whatever the answer.
func (r *OrchestratorReactor) RecoveryRequests() int64 { return r.requests.Load() }

type recoveryOutcome int

const (
	recoveryDone      recoveryOutcome = iota
	recoveryTransient                 // worth another try
	recoveryRefused                   // will not get better by retrying (wrong token, bad request)
	recoveryWaiting                   // not allowed now (lease, cooldown, budget): worth looking again later
)

// attemptRecovery makes exactly one real recovery POST, with the cooldown and the budget already decided by the caller.
func (r *OrchestratorReactor) attemptRecovery(ctx context.Context, node Node, target string) recoveryOutcome {
	return r.attempt(ctx, node, target, &recovery{charged: true})
}

// attempt is one try: the lease and the limits first, then the fencing, then the request, with how many missions the
// Orchestrator requeued. Nothing is asked of the robots by a watchdog that could not send the request anyway.
func (r *OrchestratorReactor) attempt(ctx context.Context, node Node, target string, state *recovery) recoveryOutcome {
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: defaultRecoveryTimeout}
	}
	notHolder := func() recoveryOutcome {
		r.sayOnce(node.Name, "lease", "[node-healing] recovery for %s not requested: this watchdog does not hold the lease %s (another healer does, or the orchestrator cannot be reached)\n", node.Name, r.Lease.Name())
		return recoveryWaiting
	}
	if r.Lease != nil && !r.Lease.Held() {
		return notHolder()
	}
	if !state.charged && !r.mayRecover(node.Name) {
		return recoveryWaiting
	}
	if r.Fencer != nil {
		r.mu.Lock()
		since, known := r.failingSince[node.Name]
		r.mu.Unlock()
		failingFor := time.Duration(0)
		if known {
			failingFor = r.now().Sub(since)
		}
		verdict := r.Fencer.Fence(ctx, node, target, failingFor)
		if !verdict.Safe {
			r.fenceRefused.Add(1)
			r.sayOnce(node.Name, "fence: "+verdict.Reason, "[node-healing] recovery for %s NOT requested: the robots of %s are not confirmed safe (%s); no mission is requeued\n", node.Name, target, verdict.Reason)
			return recoveryTransient
		}
		r.fenced.Add(1)
		r.printf("[node-healing] fencing confirmed for %s (dispatch node %s): %s\n", node.Name, target, verdict.Reason)
	}
	endpoint := fmt.Sprintf("%s/nodes/%s/recover", strings.TrimSuffix(r.BaseURL, "/"), url.PathEscape(target))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		r.printf("[node-healing] recovery request to orchestrator could not be built for %s: %v\n", node.Name, err)
		return recoveryRefused
	}
	req.Header.Set("Content-Type", "application/json")
	if r.Token != "" {
		req.Header.Set("Authorization", "Bearer "+r.Token)
	}
	if r.Lease != nil && !r.Lease.Apply(req) {
		return notHolder()
	}
	if !state.charged {
		if ctx.Err() != nil {
			return recoveryTransient // the node came back, or the process is stopping: nothing is spent
		}
		if !r.allowRecovery(node.Name) {
			return recoveryWaiting
		}
		state.charged = true
	}
	r.requests.Add(1)
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			r.printf("[node-healing] recovery request to orchestrator failed for %s: %v\n", node.Name, err)
		}
		return recoveryTransient
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		r.printf("[node-healing] orchestrator refused the recovery for %s (%s): ORCHESTRATOR_TOKEN is missing or wrong, so it will not be retried\n", node.Name, resp.Status)
		return recoveryRefused
	}
	if resp.StatusCode == http.StatusConflict && r.Lease != nil {
		r.printf("[node-healing] orchestrator refused the recovery for %s: this watchdog is not the holder of the lease %s\n", node.Name, r.Lease.Name())
		return recoveryWaiting
	}
	if resp.StatusCode != http.StatusOK {
		r.printf("[node-healing] orchestrator recovery for %s returned %s\n", node.Name, resp.Status)
		return recoveryTransient
	}
	var answer struct {
		RequeuedMissions []json.RawMessage `json:"requeuedMissions"`
	}
	if raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 64*1024)); rerr == nil && json.Unmarshal(raw, &answer) == nil {
		r.printf("[node-healing] requested orchestrator recovery for %s (dispatch node %s): %d mission(s) requeued\n", node.Name, target, len(answer.RequeuedMissions))
		return recoveryDone
	}
	r.printf("[node-healing] requested orchestrator recovery for %s (dispatch node %s)\n", node.Name, target)
	return recoveryDone
}
