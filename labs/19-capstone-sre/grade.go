package main

import (
	"encoding/json"
	"strings"
)

// Grader verdicts — the OutputSchema (main.go's graderSchema) constrains the
// grader agent's reply to exactly these two, same pattern as Lab 13's
// VerdictSufficient/VerdictRetry/VerdictRewrite (grade.go). This lab only
// needs two: the runbook investigator has one retrieval strategy (grow
// topK), not two (Lab 13 also has "rewrite the query" — dropped here to
// keep an already nine-node pipeline tractable; see README Teoria).
const (
	VerdictSufficient = "sufficient"
	VerdictRetry      = "retry"
)

// Routes the "route_grade" node (main.go) can emit — decideGradeRoute's
// return values, wired 1:1 to workflow.StringRoute edges out of that node,
// plus workflow.Default as the second line of defense (same reasoning as
// Lab 13's grade.go).
const (
	RouteGradeSufficient = "sufficient"
	RouteGradeRetry      = "retry"
	RouteGradeDegraded   = "degraded"
)

// Retrieval budget for the runbook investigator's retry loop — same shape
// and same values as Lab 13's defaultTopK/retryTopKStep/maxTopK/maxIterations
// (labs/13-rag-agentico-grafo/main.go), reused because they were already
// proven there against the same corpus.
const (
	defaultTopK   = 5
	retryTopKStep = 4
	maxTopK       = 20
	maxIterations = 2
)

// GraderOutput is the parsed form of the grader agent's structured JSON
// reply (main.go's graderSchema: verdict, reasoning, and — only meaningful
// when verdict is "sufficient" — the proposed remediation action). Folding
// "judge the evidence" and "propose the action" into ONE llmagent call
// (rather than two separate agents) is a deliberate simplification: the
// same evidence that tells the grader whether it's enough to act on is what
// the action recommendation would be based on anyway, and this pipeline
// already has three other LLM agents (router, grader, documentador).
type GraderOutput struct {
	Verdict     string
	Reasoning   string
	Action      string
	Service     string
	Environment string
}

// decideGradeRoute is the entire routing policy for the evidence-grading
// loop — pure, no agent.Context, no I/O, exhaustively table-tested
// (grade_test.go) — same separation of concerns as Lab 13's decideRoute
// (grade.go): the impure part (reading/incrementing the iteration counter,
// deciding the next node's payload) lives in routeGrade (main.go), which
// calls this function and acts on the answer, never the reverse.
//
// Policy:
//
//  1. VerdictSufficient always proceeds to the guardrail — even at or past
//     the iteration budget. A grade that says the evidence is good is good
//     regardless of how many retries it took.
//  2. VerdictRetry forwards to another retrieval round only while
//     iter < maxIter; at or past maxIter it degrades instead of looping
//     again (iter == maxIter reads as "the maxIter-th grade already ran",
//     hence >=, not >).
//  3. Anything else — empty, wrong case, garbage, a grader that violated
//     its own OutputSchema — degrades UNCONDITIONALLY, ignoring iter and
//     maxIter entirely. A malformed grade can never, by itself, keep the
//     loop running, no matter how much budget remains.
func decideGradeRoute(verdict string, iter, maxIter int) string {
	switch verdict {
	case VerdictSufficient:
		return RouteGradeSufficient
	case VerdictRetry:
		if iter >= maxIter {
			return RouteGradeDegraded
		}
		return RouteGradeRetry
	default:
		return RouteGradeDegraded
	}
}

// parseGraderOutput converts the grade AgentNode's raw output into a
// GraderOutput. With OutputSchema set, AgentNode delivers the reply as
// map[string]any, not a JSON string (workflow/agent_node.go — verified live
// the same way Lab 08/13 verified it for their own schema-constrained
// nodes); the string branch is a defensive fallback. Never errors: a shape
// this cannot make sense of comes back as the zero GraderOutput{} (Verdict
// == ""), which decideGradeRoute's default branch already treats as an
// unconditional degrade.
func parseGraderOutput(in any) GraderOutput {
	switch v := in.(type) {
	case map[string]any:
		return GraderOutput{
			Verdict:     str(v["verdict"]),
			Reasoning:   str(v["reasoning"]),
			Action:      str(v["action"]),
			Service:     str(v["service"]),
			Environment: str(v["environment"]),
		}
	case string:
		var payload struct {
			Verdict     string `json:"verdict"`
			Reasoning   string `json:"reasoning"`
			Action      string `json:"action"`
			Service     string `json:"service"`
			Environment string `json:"environment"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &payload); err != nil {
			return GraderOutput{}
		}
		return GraderOutput{
			Verdict: payload.Verdict, Reasoning: payload.Reasoning,
			Action: payload.Action, Service: payload.Service, Environment: payload.Environment,
		}
	default:
		return GraderOutput{}
	}
}

// str type-asserts a map value to string, defaulting to "" for anything
// else (missing key, nil, wrong type) — the same permissive-decode
// discipline parseGraderOutput needs for every field it reads out of a
// map[string]any of uncertain shape.
func str(v any) string {
	s, _ := v.(string)
	return s
}

// nextTopK grows the retrieval request with the iteration count — same
// bet as Lab 13's retrieveChunks: a "retry" verdict means the right chunk
// exists in the corpus but didn't make the previous, smaller topK cut.
func nextTopK(iteration int) int {
	topK := defaultTopK + iteration*retryTopKStep
	if topK > maxTopK {
		topK = maxTopK
	}
	return topK
}
