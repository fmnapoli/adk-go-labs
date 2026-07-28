package main

import (
	"encoding/json"

	"google.golang.org/adk/v2/agent"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// IncidentState is the scratch payload threaded through session state
// across the whole triage → investigate → grade → guard → approve →
// execute → document pipeline — the same "loopState in session.State"
// mechanism Lab 08 (alertStateKey) and Lab 13 (loopStateKey) use, for
// exactly the same reason: several nodes in this graph are AgentNodes
// wrapping an llmagent with OutputSchema, and AgentNode.Run only ever
// exposes that agent's OWN structured reply as Event.Output — never the
// input the node was called with (workflow/agent_node.go). Everything
// downstream nodes need that ISN'T part of an agent's own reply — the
// original Alert, the investigators' Findings, the retrieved runbook
// evidence, the loop's iteration counter, the guard/approval/execution
// outcome — has to survive in session state instead.
type IncidentState struct {
	Alert Alert

	Findings []Finding

	RunbookQuery   string
	RunbookResults []rag.Result
	Iteration      int

	Verdict           string
	Reasoning         string
	Action            string
	TargetService     string
	TargetEnvironment string

	GuardDecision string
	GuardReason   string

	ApprovalDecision string
	ApprovalReason   string

	ExecutionDetail string
}

// incidentStateKey is scoped by ctx.InvocationID(), not fixed — same
// reasoning Lab 13's loopStateKey documents: it keeps this incident's
// scratch state isolated from any OTHER incident sharing the same
// session's live state map, not tied to a single node or turn.
// runner/run_node.go's resolveInvocationID reuses the paused run's
// invocation ID for the resume turn, so the SAME key is computed on both
// sides of a pause/resume — this was verified live by printing
// ctx.InvocationID() on both sides of a real pause/resume and confirming
// it is byte-identical, not assumed from a docstring. That byte-identical
// key does NOT, by itself, mean this state survives the pause: see
// getIncidentState's comment below for why — in THIS pipeline, as
// written, nothing written under this key before the approve checkpoint
// is ever read back after it.
func incidentStateKey(ctx agent.Context) string {
	return "lab19_incident:" + ctx.InvocationID()
}

// getIncidentState/setIncidentState use ctx.State() — this file started
// with ctx.Session().State() instead, mirroring Lab 13's loopStateKey, and
// switching to ctx.State() was tried as the fix for a real bug (see
// buildApproveNode's comment, main.go). It is harmless, but — verified
// directly against reference/adk-go, not assumed — it is a NO-OP for
// durability, not a fix: callbackContextState.Set
// (agent/common_context.go:441) ends by calling
// c.ctx.invocationContext.Session().State().Set(key, val) — the EXACT SAME
// call ctx.Session().State().Set makes. ctx.State() additionally mirrors
// the value onto ctx.Actions().StateDelta, but that mirror is a dead end
// for every node in this file: session.NewEvent (session/session.go:226)
// always allocates a FRESH, empty Actions.StateDelta, and neither
// FunctionNode.Run/runEmitting (workflow/function_node.go:322-382, the
// machinery behind every NewFunctionNode/NewEmittingFunctionNode in this
// pipeline) nor NewRequestInputEvent (workflow/request_input.go:72, what
// approve's HITL pause emits) ever copies ctx.Actions().StateDelta onto
// the event it builds. Only session/inmemory.go's AppendEvent, via
// updateSessionState (inmemory.go:197,460), folds an event's StateDelta
// into durable session state — and since the events this pipeline's nodes
// emit never carry one, BOTH ctx.State() and ctx.Session().State() write
// only to the session's in-memory "live map" here, and NEITHER survives
// being reloaded across two separate r.Run calls, even against
// session.InMemoryService(), even though runner/run_node.go's
// resolveInvocationID correctly reuses the same InvocationID across the
// pause/resume boundary. main.go's buildApproveNode comment already said
// this correctly ("BOTH ctx.Session().State() and ctx.State() lose a
// value ... across that boundary"); an earlier version of THIS comment
// disagreed with it, which was the bug — not the code, just the claim.
//
// What DOES cross a pause/resume boundary in this pipeline is re-entry
// (buildApproveNode's RerunOnResume: &true), and it does so by a
// completely different mechanism: on resume, the engine reconstructs the
// paused run by replaying persisted event history
// (workflow/persistence.go's ReconstructRunState:80 /
// collectNodeOutputs:201), which reads each node's typed Event.Output
// straight off the durable event record and feeds it back as the next
// node's typed input — independent of session state entirely. That is how
// approveFn gets guard's original IncidentState back on resume, and it is
// also why getIncidentState/setIncidentState never actually need to
// survive the pause boundary in THIS pipeline as written: every read
// after the approve checkpoint (buildCloseLoopFn's getIncidentState,
// main.go) is preceded, in the SAME turn, by execute.go's persist writing
// a fresh copy — a value written before the pause is never read back
// after a reload. This state exists for intra-turn bookkeeping (the same
// job Lab 13's loopStateKey does), not for crossing the HITL boundary;
// ctx.State() is kept over ctx.Session().State() only because it is the
// more idiomatic callback-context API, not because of any durability
// difference between the two.
//
// getIncidentState accepts a map[string]any as a defensive fallback
// alongside the direct IncidentState type assertion — same posture as every
// other permissive decoder in this lab (parseGraderOutput, parsePostmortem)
// — because a database-backed session.Service (ADK_LAB_SESSION=sqlite) can
// round-trip a Go value through its own encoding and hand it back as a
// generic map (Lab 03 documented the identical shape of problem: "a
// []string comes back as []any from SQLite"). Session.InMemoryService()
// does not do this — the type assertion succeeds directly there — but the
// fallback keeps the durable-session path (Lab 11's whole point) from
// silently losing the incident's state.
func getIncidentState(ctx agent.Context) (IncidentState, bool) {
	v, err := ctx.State().Get(incidentStateKey(ctx))
	if err != nil {
		return IncidentState{}, false
	}
	switch st := v.(type) {
	case IncidentState:
		return st, true
	case map[string]any:
		b, err := json.Marshal(st)
		if err != nil {
			return IncidentState{}, false
		}
		var out IncidentState
		if err := json.Unmarshal(b, &out); err != nil {
			return IncidentState{}, false
		}
		return out, true
	default:
		return IncidentState{}, false
	}
}

func setIncidentState(ctx agent.Context, st IncidentState) error {
	return ctx.State().Set(incidentStateKey(ctx), st)
}
