package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// TestFlakyCall covers the deterministic pure function directly: the first
// flakyFailCount attempts fail with a wrapped ErrTransient, everything after
// succeeds. No graph, no clock, no goroutines.
func TestFlakyCall(t *testing.T) {
	tests := []struct {
		attempt int
		wantErr bool
	}{
		{attempt: 1, wantErr: true},
		{attempt: 2, wantErr: true},
		{attempt: 3, wantErr: false},
		{attempt: 4, wantErr: false},
		{attempt: 100, wantErr: false},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("attempt=%d", tc.attempt), func(t *testing.T) {
			err := flakyCall(tc.attempt)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("flakyCall(%d) = nil, want an error", tc.attempt)
				}
				if !errors.Is(err, ErrTransient) {
					t.Errorf("flakyCall(%d) = %v, want it to wrap ErrTransient", tc.attempt, err)
				}
				return
			}
			if err != nil {
				t.Errorf("flakyCall(%d) = %v, want nil", tc.attempt, err)
			}
		})
	}
}

// TestClassifyErr is the table for the ShouldRetry predicate itself — the
// piece the README's Teoria argues matters more than MaxAttempts. Covers the
// four cases the brief asks for (transient/permanent/nil/wrapped) plus
// context.DeadlineExceeded, which the "timeout" mode in main.go depends on
// being classified as NOT retryable.
func TestClassifyErr(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil is never retryable", err: nil, want: false},
		{name: "bare ErrTransient retries", err: ErrTransient, want: true},
		{
			name: "ErrTransient wrapped once (%w) still retries — errors.Is unwraps",
			err:  fmt.Errorf("dependency call failed: %w", ErrTransient),
			want: true,
		},
		{
			name: "ErrTransient wrapped through two layers of %w still retries",
			err:  fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", ErrTransient)),
			want: true,
		},
		{name: "bare ErrPermanent does not retry", err: ErrPermanent, want: false},
		{
			name: "ErrPermanent wrapped (%w) does not retry",
			err:  fmt.Errorf("restart_service: unknown service %q: %w", "shadow-billing", ErrPermanent),
			want: false,
		},
		{
			name: "an unrecognized error does not retry (allowlist, not blocklist)",
			err:  errors.New("some other failure classifyErr has never seen"),
			want: false,
		},
		{
			name: "context.DeadlineExceeded does not retry — same short timeout would just fail again",
			err:  context.DeadlineExceeded,
			want: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyErr(tc.err); got != tc.want {
				t.Errorf("classifyErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// runGraph is the shared harness for the offline graph-level tests below: it
// runs root against a single text input and returns every error the run
// produced (nil-free) plus the wall-clock duration. No LLM, no network —
// same pattern as labs/07-graph-basico and labs/09-fanout-fanin.
func runGraph(t *testing.T, root agent.Agent, input string) ([]error, time.Duration) {
	t.Helper()
	r, err := runner.NewInMemory("lab14-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: input}}}

	var errs []error
	start := time.Now()
	for _, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errs, time.Since(start)
}

// TestResilientGraph_NoRetryConfigFailsOnFirstAttempt is "none" mode: with no
// RetryConfig at all, flakyCall's first failure (attempt 1, always an error —
// flakyFailCount is 2) is final. The error text itself ("attempt 1/2")
// proves the node never got a second try — a stronger check than merely
// "an error happened".
func TestResilientGraph_NoRetryConfigFailsOnFirstAttempt(t *testing.T) {
	root, err := buildResilientGraph("none")
	if err != nil {
		t.Fatalf("buildResilientGraph(none): %v", err)
	}
	errs, elapsed := runGraph(t, root, "checkout-api")

	if len(errs) != 1 {
		t.Fatalf("run produced %d errors, want exactly 1: %v", len(errs), errs)
	}
	if !errors.Is(errs[0], ErrTransient) {
		t.Errorf("error = %v, want it to wrap ErrTransient", errs[0])
	}
	if !strings.Contains(errs[0].Error(), "attempt 1/2") {
		t.Errorf("error = %q, want it to mention \"attempt 1/2\" (proof only ONE attempt ran)", errs[0].Error())
	}
	// No RetryConfig means no scheduled backoff at all — this should be
	// near-instant. 200ms is a generous ceiling: even a heavily loaded test
	// machine should not take 200ms to run three in-process function nodes
	// with zero sleeps and zero retries.
	if elapsed > 200*time.Millisecond {
		t.Errorf("elapsed = %v, want well under 200ms (no retry scheduled means no backoff wait)", elapsed)
	}
}

// TestResilientGraph_DefaultAndTunedConvergeWithinBudget covers "default" and
// "tuned": both override ShouldRetry with classifyErr, so both retry the two
// transient failures flakyCall produces and succeed on attempt 3 — within
// budget for either mode's MaxAttempts. "tuned" additionally must be
// dramatically faster (its InitialDelay is 50x smaller), which is the
// point of the mode existing.
func TestResilientGraph_DefaultAndTunedConvergeWithinBudget(t *testing.T) {
	for _, mode := range []string{"default", "tuned"} {
		t.Run(mode, func(t *testing.T) {
			root, err := buildResilientGraph(mode)
			if err != nil {
				t.Fatalf("buildResilientGraph(%s): %v", mode, err)
			}
			errs, elapsed := runGraph(t, root, "checkout-api")
			t.Logf("mode=%s elapsed=%v", mode, elapsed)

			if len(errs) != 0 {
				t.Fatalf("run produced errors, want it to converge by attempt 3: %v", errs)
			}
			if mode == "tuned" {
				// "default"'s InitialDelay alone is 1s; two retries put its
				// floor around 3s (1s + 2s, see the backoff test below for
				// the exact math). "tuned" uses a 20ms InitialDelay, so its
				// total should land under half a second even with process
				// scheduling noise — a loose bound, not a tight one, chosen
				// so this fails only if "tuned" silently regressed to
				// something close to "default"'s timing, not from ordinary
				// machine load.
				if elapsed > 500*time.Millisecond {
					t.Errorf("tuned mode elapsed = %v, want well under 500ms", elapsed)
				}
			}
		})
	}
}

// TestResilientGraph_TimeoutFires is "timeout" mode: workDuration (400ms)
// deliberately outlasts NodeConfig.Timeout (80ms), so the node's own select
// on ctx.Done() returns context.DeadlineExceeded well before flakyCall would
// even run. Asserts both that the specific error surfaces AND that the
// run stopped near the 80ms Timeout, not anywhere near the 400ms
// workDuration — proof the timeout, not the simulated work, is what ended
// the node's single attempt no RetryConfig follows.
func TestResilientGraph_TimeoutFires(t *testing.T) {
	root, err := buildResilientGraph("timeout")
	if err != nil {
		t.Fatalf("buildResilientGraph(timeout): %v", err)
	}
	errs, elapsed := runGraph(t, root, "checkout-api")

	if len(errs) != 1 {
		t.Fatalf("run produced %d errors, want exactly 1: %v", len(errs), errs)
	}
	if !errors.Is(errs[0], context.DeadlineExceeded) {
		t.Errorf("error = %v, want it to wrap context.DeadlineExceeded", errs[0])
	}
	// Loose window: at least half the configured 80ms Timeout must have
	// elapsed (the node cannot fail before the deadline it is bounded by),
	// and well under the 400ms workDuration it never reaches — a machine
	// would need to be roughly 4x slower than this box for that upper bound
	// to be a false failure, and if it ever is this loose, the interesting
	// case (timeout firing before the simulated work finishes) is broken
	// for real, not just slow.
	if elapsed < 40*time.Millisecond {
		t.Errorf("elapsed = %v, want >= 40ms (at least half of the 80ms Timeout)", elapsed)
	}
	if elapsed > 300*time.Millisecond {
		t.Errorf("elapsed = %v, want well under the 400ms workDuration (timeout should cut the attempt short)", elapsed)
	}
}

// TestResilientGraph_UnknownModeIsRejected guards buildResilientGraph's
// default case — a typo'd ADK_LAB_RETRY should fail loudly at build time,
// not silently fall back to some default policy.
func TestResilientGraph_UnknownModeIsRejected(t *testing.T) {
	if _, err := buildResilientGraph("yolo"); err == nil {
		t.Fatal("buildResilientGraph(\"yolo\") = nil error, want a rejection")
	}
}

// TestNodeRetry_BackoffIsExponentialNotConstant is the evidence, not the
// assertion, for the one property no field-value inspection can prove: that
// CalculateDelay's exponential curve (BackoffFactor=2.0) actually produces a
// LARGER total wait than a constant delay (BackoffFactor=1.0) for the SAME
// number of failures — as opposed to, say, a scheduler that reads
// BackoffFactor but never applies it. Jitter is 0 for both runs so the
// expected totals are exact, not probabilistic (see
// TestCalculateDelay_JitterFallsWithinBand below for jitter's own test).
//
// Math (retry.go's CalculateDelay: delay = InitialDelay * BackoffFactor^(failedAttempts-1)):
// failCount=4 failures scheduled 4 delays, at failedAttempts=1..4.
//
//	constant (factor=1.0):    ID*(1+1+1+1)          = 4*ID  = 60ms
//	exponential (factor=2.0): ID*(1+2+4+8)           = 15*ID = 225ms
//
// The margin below (exponential > 2x constant) is deliberately loose — the
// true ratio is 3.75x — following labs/09-fanout-fanin's
// TestFanOut_MaxConcurrencyTiming precedent: a machine would have to distort
// goroutine/timer scheduling enough to shrink a 3.75x gap under 2x for this
// to false-fail, which is a considerably heavier load than CI or a busy
// laptop produces.
func TestNodeRetry_BackoffIsExponentialNotConstant(t *testing.T) {
	const initialDelay = 15 * time.Millisecond
	const failCount = 4 // fails attempts 1..4, succeeds on attempt 5

	build := func(t *testing.T, backoffFactor float64) time.Duration {
		t.Helper()
		fail := func(n int) error {
			if n <= failCount {
				return fmt.Errorf("attempt %d/%d failed: %w", n, failCount, ErrTransient)
			}
			return nil
		}
		node := buildFlakyNode(fail, 0, workflow.NodeConfig{
			RetryConfig: &workflow.RetryConfig{
				MaxAttempts:   failCount + 1,
				InitialDelay:  initialDelay,
				BackoffFactor: backoffFactor,
				Jitter:        0, // deterministic delays — see doc comment above
				ShouldRetry:   classifyErr,
			},
		})
		edges := workflow.Chain(workflow.Start, node)
		w, err := workflowagent.New(workflowagent.Config{Name: "backoff_timing", Edges: edges})
		if err != nil {
			t.Fatalf("workflowagent.New: %v", err)
		}
		errs, elapsed := runGraph(t, w, "checkout-api")
		if len(errs) != 0 {
			t.Fatalf("backoffFactor=%v run produced errors, want it to converge: %v", backoffFactor, errs)
		}
		return elapsed
	}

	constant := build(t, 1.0)
	exponential := build(t, 2.0)
	t.Logf("backoffFactor=1.0 (constant): %v   backoffFactor=2.0 (exponential): %v   (expected ~%v vs ~%v)",
		constant, exponential, 4*initialDelay, 15*initialDelay)

	if exponential <= constant {
		t.Fatalf("exponential total %v <= constant total %v, want exponential clearly larger", exponential, constant)
	}
	if exponential < 2*constant {
		t.Errorf("exponential total %v not clearly larger than constant total %v (want >= 2x; true ratio is 3.75x) — "+
			"backoff may have collapsed to a constant delay", exponential, constant)
	}
}

// TestCalculateDelay_ZeroJitterIsDeterministic exercises workflow.CalculateDelay
// directly — no graph, no goroutines, microseconds — confirming the exact
// exponential progression the timing test above depends on.
func TestCalculateDelay_ZeroJitterIsDeterministic(t *testing.T) {
	cfg := &workflow.RetryConfig{InitialDelay: 50 * time.Millisecond, BackoffFactor: 2.0, Jitter: 0}
	want := []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond}
	for i, w := range want {
		failedAttempts := i + 1
		if got := workflow.CalculateDelay(cfg, failedAttempts); got != w {
			t.Errorf("CalculateDelay(failedAttempts=%d) = %v, want %v", failedAttempts, got, w)
		}
	}
}

// TestCalculateDelay_JitterFallsWithinBand is jitter's own test, kept
// separate from the backoff-shape test per the brief: assert the delay
// lands inside the documented band (delay * (1 ± Jitter)), never at one
// exact value, and confirm repeated calls actually vary — a jitter
// implementation that silently clamped to the band's midpoint every time
// would pass a single-sample band check but not this "seen variation" one.
func TestCalculateDelay_JitterFallsWithinBand(t *testing.T) {
	cfg := &workflow.RetryConfig{InitialDelay: 100 * time.Millisecond, BackoffFactor: 2.0, Jitter: 0.3}
	const failedAttempts = 2 // base delay = 100ms * 2^1 = 200ms
	base := 200 * time.Millisecond
	lower := time.Duration(float64(base) * 0.7)
	upper := time.Duration(float64(base) * 1.3)

	var first time.Duration
	seenVariation := false
	for i := 0; i < 50; i++ {
		d := workflow.CalculateDelay(cfg, failedAttempts)
		if d < lower || d > upper {
			t.Fatalf("CalculateDelay = %v, want within [%v, %v] (base %v ± jitter %.1f)", d, lower, upper, base, cfg.Jitter)
		}
		if i == 0 {
			first = d
		} else if d != first {
			seenVariation = true
		}
	}
	if !seenVariation {
		t.Errorf("50 calls to CalculateDelay all returned exactly %v — want jitter to vary the delay run to run", first)
	}
}

// TestFlakyNode_AttemptCounterIsPerNode confirms buildFlakyNode's attempt
// counter is scoped to the *workflow.FunctionNode it returns, not shared
// package-global state — two nodes built independently must both start
// counting from attempt 1. Guards against a future refactor accidentally
// hoisting `attempts` out of the closure.
func TestFlakyNode_AttemptCounterIsPerNode(t *testing.T) {
	var calls int32
	fail := func(n int) error {
		atomic.AddInt32(&calls, 1)
		if n != 1 {
			return fmt.Errorf("want first call to see attempt=1, got %d", n)
		}
		return nil
	}

	for i := 0; i < 2; i++ {
		node := buildFlakyNode(fail, 0, workflow.NodeConfig{})
		edges := workflow.Chain(workflow.Start, node)
		w, err := workflowagent.New(workflowagent.Config{Name: "counter_scope", Edges: edges})
		if err != nil {
			t.Fatalf("workflowagent.New: %v", err)
		}
		errs, _ := runGraph(t, w, "checkout-api")
		if len(errs) != 0 {
			t.Fatalf("run %d produced errors: %v", i, errs)
		}
	}
	if calls != 2 {
		t.Fatalf("fail called %d times across 2 independent nodes, want 2", calls)
	}
}
