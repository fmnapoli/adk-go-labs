package main

import (
	"errors"
	"fmt"
	"sync/atomic"

	"google.golang.org/adk/v2/agent"
)

// ErrPermanentExecution marks an execute failure that retrying can never
// fix (Lab 14's ErrPermanent pattern, labs/14-resiliencia-reflexao/retry.go)
// — classifyExecErr treats it as non-retryable regardless of attempts
// remaining.
var ErrPermanentExecution = errors.New("permanent execution error")

// classifyExecErr is this node's ShouldRetry — DefaultRetryConfig()'s own
// predicate would happily retry ErrPermanentExecution too (it excludes only
// ErrInputValidation), so this overrides it, same pattern Lab 14's
// "default"/"tuned" modes use (classifyErr, labs/14-resiliencia-reflexao/flaky.go).
func classifyExecErr(err error) bool {
	return !errors.Is(err, ErrPermanentExecution)
}

// executionKey is the durable idempotency ledger key for one incident's
// execute node. It is NOT temp:-prefixed and NOT keyed only by session —
// keyed by ctx.InvocationID(), which resume.go's ResumeOrRequestInput keeps
// STABLE across a pause/resume (Lab 11: "resume reusa o invocation ID que
// pausou") and across every retry attempt the scheduler schedules for THIS
// activation (same context, same session, per node retry). Reading this key
// back before ever touching the real side effect is what makes the
// execute node idempotent under BOTH replay mechanisms this pipeline uses:
// workflow.RetryConfig (Lab 14) and HITL resume (Lab 11) — see the README's
// Teoria for why a temp:-prefixed key would NOT be safe here (Lab 13 proved
// a temp: key still leaks into the live in-memory map across turns of the
// SAME session; this key deliberately does not use that prefix at all,
// sidestepping the question of whether it would be trimmed).
func executionKey(ctx agent.Context) string {
	return "lab19_exec:" + ctx.InvocationID()
}

// executeAction builds the "execute" node's body. fail simulates a
// dependency that is flaky on its first N attempts — same shape as Lab 14's
// buildFlakyNode(fail func(attempt int) error, ...) — letting main.go (or a
// test) control exactly how many times it fails before succeeding, or pass
// nil for "never fails". attempts/tickets are captured once per built node
// (once per graph), matching one activation series per run — same
// reasoning as Lab 14's buildFlakyNode.
//
// The node's IN type is IncidentState — approve (main.go's approveFn), on
// re-entry, hands back the FULL merged state (including
// ApprovalDecision/ApprovalReason), not just the human's raw decision. See
// buildApproveNode's comment for why this pipeline uses re-entry rather
// than Lab 11's default handoff.
//
// Guard/approval decisions gate the side effect BEFORE the idempotency
// ledger is even consulted: a vetoed or rejected incident never performs an
// action and never writes a ledger entry, so re-running the SAME invocation
// (e.g. a retried node upstream) keeps producing the same "skipped" detail,
// which is itself idempotent — there is nothing here that could double a
// "skip".
func executeAction(fail func(attempt int) error) func(agent.Context, IncidentState) (IncidentState, error) {
	var attempts int32
	var tickets int32

	// persist saves st to session state (getIncidentState/setIncidentState,
	// incidentstate.go) before returning it, so document/close_loop — which
	// read the FINAL incident state back from session state, not from their
	// own typed input (AgentNode strips input; see IncidentState's doc
	// comment) — see ExecutionDetail. Every return path below goes through
	// this, including the two "skipped" paths: a vetoed or rejected
	// incident still needs its ExecutionDetail persisted so the postmortem
	// can say so.
	persist := func(ctx agent.Context, st IncidentState) (IncidentState, error) {
		if err := setIncidentState(ctx, st); err != nil {
			return IncidentState{}, fmt.Errorf("execute: save incident state: %w", err)
		}
		return st, nil
	}

	return func(ctx agent.Context, st IncidentState) (IncidentState, error) {
		if st.GuardDecision == RouteGuardVetoed {
			st.ExecutionDetail = fmt.Sprintf("execution skipped: action %q vetoed by guardrail (%s)", st.Action, st.GuardReason)
			return persist(ctx, st)
		}
		if st.ApprovalDecision != string(DecisionApprove) {
			st.ExecutionDetail = fmt.Sprintf("execution skipped: decision=%s reason=%q", st.ApprovalDecision, st.ApprovalReason)
			return persist(ctx, st)
		}

		key := executionKey(ctx)
		if v, err := ctx.Session().State().Get(key); err == nil {
			if detail, ok := v.(string); ok {
				st.ExecutionDetail = detail + " (idempotent replay: side effect NOT repeated)"
				return persist(ctx, st)
			}
		}

		n := int(atomic.AddInt32(&attempts, 1))
		if fail != nil {
			if err := fail(n); err != nil {
				return IncidentState{}, fmt.Errorf("execute: attempt %d: %w", n, err)
			}
		}

		ticket := atomic.AddInt32(&tickets, 1)
		detail := fmt.Sprintf("action %q executed on %s (%s), ticket #%d (succeeded on attempt %d)",
			st.Action, st.TargetService, st.TargetEnvironment, ticket, n)
		if err := ctx.Session().State().Set(key, detail); err != nil {
			return IncidentState{}, fmt.Errorf("execute: record idempotency ledger: %w", err)
		}
		st.ExecutionDetail = detail
		return persist(ctx, st)
	}
}

// flakyNTimes returns a fail function that fails with ErrTransientExecution
// on the first n attempts and succeeds from attempt n+1 onward — the
// executor's equivalent of Lab 14's flakyCall, used to demonstrate
// RetryConfig actually converging (README Exercícios, item 3).
func flakyNTimes(n int) func(attempt int) error {
	return func(attempt int) error {
		if attempt <= n {
			return fmt.Errorf("dependency temporarily unavailable (attempt %d/%d): %w", attempt, n, ErrTransientExecution)
		}
		return nil
	}
}

// ErrTransientExecution marks a failure classifyExecErr treats as
// retryable — the mirror image of ErrPermanentExecution.
var ErrTransientExecution = errors.New("transient execution error")

// alwaysPermanentFailure never converges (Lab 14's "ShouldRetry always
// true, over a permanent error" scenario, Exercício 4) — every attempt
// returns ErrPermanentExecution, so classifyExecErr must refuse to retry it.
func alwaysPermanentFailure(_ int) error { return ErrPermanentExecution }
