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
// reasoning Lab 13's loopStateKey documents. It stays scoped this way even
// though this state now DOES need to survive a HITL pause/resume (unlike
// Lab 13's purely intra-turn loop counter): runner/run_node.go's
// resolveInvocationID reuses the paused run's invocation ID for the resume
// turn precisely so a resume "rehydrates" into the SAME logical run — this
// was verified live (see the comment on getIncidentState below) by printing
// ctx.InvocationID() on both sides of a real pause/resume and confirming it
// is byte-identical, not assumed from a docstring.
func incidentStateKey(ctx agent.Context) string {
	return "lab19_incident:" + ctx.InvocationID()
}

// getIncidentState/setIncidentState use ctx.State() — NOT
// ctx.Session().State(), which is what this file used at first, mirroring
// Lab 13's loopStateKey. That was wrong for THIS pipeline, and running it
// end to end (not any test — the offline graph tests never exercise two
// separate r.Run calls with a real Qdrant/session backend) is what caught
// it: ctx.Session().State() writes only to session.Session's in-memory
// "live map" (session/inmemory.go's (*state).Set), and that live map does
// NOT survive being reloaded — which the runner DOES do between two
// separate r.Run calls, even against session.InMemoryService(), even
// though runner/run_node.go's resolveInvocationID correctly reuses the same
// InvocationID across the pause/resume boundary. Lab 13's loop never hits
// this because its entire retrieve/grade/route loop runs inside ONE r.Run
// call (no pause in between) — this pipeline's HITL checkpoint (Lab 11)
// means the SAME incidentStateKey has to resolve correctly across TWO
// r.Run calls, so it has to go through the mechanism that actually gets
// replayed on reload: ctx.State() (callbackContextState), which records
// the value on the current event's Actions.StateDelta — the part of the
// session's persisted event history a reload DOES fold back into state.
// The trade-off Lab 13 was avoiding (loop bookkeeping cluttering the
// persisted transcript) is not a cost here: this state IS the incident's
// real trail, worth persisting.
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
