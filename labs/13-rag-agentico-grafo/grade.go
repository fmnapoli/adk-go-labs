package main

import (
	"encoding/json"
	"strings"
)

// Verdict values the grader agent's OutputSchema (main.go's graderSchema)
// constrains the model to. They are also, not coincidentally, three of the
// four workflow.StringRoute values wired out of the "route" node — the
// grader's own verdict IS the graph's routing signal, the same pattern Lab
// 08 used for its LLM-router mode (labs/08-routing/main.go's "route" field).
const (
	VerdictSufficient = "sufficient"
	VerdictRetry      = "retry"
	VerdictRewrite    = "rewrite"
)

// Route values decideRoute returns. main.go wires each one as a
// workflow.StringRoute edge out of the "route" node, plus a workflow.Default
// edge to answer_degraded as a second, structural line of defense (see the
// decideRoute doc comment for why that second line of defense should, in
// practice, never fire).
const (
	RouteAnswer         = "answer"
	RouteRetry          = "retry"
	RouteRewrite        = "rewrite"
	RouteAnswerDegraded = "answer_degraded"
)

// Grade is the parsed form of the grader agent's structured JSON reply
// (main.go's graderSchema: {"verdict": ..., "reasoning": ...}). Reasoning is
// carried forward into session state so the "rewrite" node can react to
// SPECIFICALLY what the grader found lacking, instead of guessing.
type Grade struct {
	Verdict   string
	Reasoning string
}

// decideRoute is the entire routing policy for the corrective-RAG loop,
// and the one function in this lab that MUST be proven, by table test, to
// never return a route that can loop once the iteration budget (maxIter) is
// spent. It is pure — no agent.Context, no session, no I/O — on purpose:
// the impure part (reading/incrementing the iteration counter in session
// state, deciding what payload to hand the next node) lives in the "route"
// node (main.go), which calls this function and then acts on its answer.
// Keeping the two separated is what makes this exhaustively table-testable
// without a fake graph or a fake LLM.
//
// Policy, in order:
//
//  1. VerdictSufficient always answers — even at or past the iteration
//     budget. A grade that says the evidence is good is good regardless of
//     how many attempts it took to get there; penalizing a successful
//     grade for the loop's own history would throw away a correct answer
//     for no reason.
//  2. Any other value is treated as "insufficient, and iter counts toward
//     the budget": VerdictRetry/VerdictRewrite forward to the matching
//     route ONLY while iter < maxIter; at or past maxIter (iter >= maxIter)
//     every insufficient verdict — regardless of which corrective action it
//     asked for — degrades instead of looping again. iter == maxIter is
//     read as "the maxIter-th grade already ran; there is no attempt left",
//     which is why the comparison is >=, not >.
//  3. Anything decideRoute does not recognize as one of the three known
//     verdicts (empty string, wrong case, garbage, a grader that violated
//     its own OutputSchema somehow) degrades UNCONDITIONALLY, ignoring
//     iter and maxIter entirely. This is the guarantee the README's broken
//     exercise exists to demonstrate the absence of: a malformed grade can
//     never, by itself, cause another loop iteration, no matter how much
//     budget remains.
func decideRoute(g Grade, iter, maxIter int) string {
	switch g.Verdict {
	case VerdictSufficient:
		return RouteAnswer
	case VerdictRetry:
		if iter >= maxIter {
			return RouteAnswerDegraded
		}
		return RouteRetry
	case VerdictRewrite:
		if iter >= maxIter {
			return RouteAnswerDegraded
		}
		return RouteRewrite
	default:
		return RouteAnswerDegraded
	}
}

// parseGradeOutput converts the grade AgentNode's raw output into a Grade.
//
// With OutputSchema set, the ADK parses the model's JSON itself and hands
// AgentNode's output as map[string]any — NOT a JSON string (verified the
// same way Lab 08's parseClassifierOutput comment documents: by
// instrumenting this exact function while running the graph end-to-end;
// see the m5-task-3 report for the transcript). The string branch below is
// a defensive fallback for a model backend or OutputSchema change that goes
// back to raw text, mirroring Lab 08 exactly.
//
// parseGradeOutput never errors: a shape it cannot make sense of comes back
// as the zero Grade{} (Verdict == ""), which decideRoute's default branch
// already treats as an unconditional degrade. Keeping this function
// total — no error return for the caller to (mis)handle — is what makes
// "a malformed grade never loops" hold no matter how creatively malformed
// the input is; there is no error path here for a caller to accidentally
// swallow or retry on.
func parseGradeOutput(in any) Grade {
	switch v := in.(type) {
	case map[string]any:
		verdict, _ := v["verdict"].(string)
		reasoning, _ := v["reasoning"].(string)
		return Grade{Verdict: verdict, Reasoning: reasoning}
	case string:
		var payload struct {
			Verdict   string `json:"verdict"`
			Reasoning string `json:"reasoning"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &payload); err != nil {
			return Grade{}
		}
		return Grade{Verdict: payload.Verdict, Reasoning: payload.Reasoning}
	default:
		return Grade{}
	}
}
