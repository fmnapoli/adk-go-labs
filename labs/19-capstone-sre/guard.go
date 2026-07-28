package main

import "strings"

// RouteGuardAllowed/RouteGuardVetoed are the two routes the "guard" node
// (main.go) emits — Lab 15's veto, expressed as a graph route instead of a
// BeforeToolCallback, because this pipeline has no tool call to intercept:
// the "action" here is a plain field in GraderOutput, not a functiontool
// invocation. The GUARANTEE is the same one Lab 15 proved for
// beforeToolGuard: a forbidden action is refused unconditionally, before
// the human ever sees an approval prompt — no operator, however rushed, can
// approve what the code already refused to offer.
const (
	RouteGuardAllowed = "allowed"
	RouteGuardVetoed  = "vetoed"
)

// forbiddenAction is this lab's guardrail #2 (Lab 15's pattern):
// purge_environment targeting production is refused unconditionally, in
// code, regardless of what the grader's Reasoning says or how confident it
// sounded. Same scenario, same tool name, same environment string as Lab
// 15's beforeToolGuard (labs/15-guardrails/main.go) — reused verbatim
// because "wipe production because an LLM recommended it" is exactly the
// class of mistake a code guardrail exists to make structurally impossible,
// and re-inventing a different forbidden action here would only obscure
// that this is the same guarantee, not a new one.
//
// Pure: no agent.Context, no I/O — table-tested by guard_test.go.
func forbiddenAction(action, environment string) (forbidden bool, reason string) {
	if strings.EqualFold(action, actionPurgeEnvironment) && strings.EqualFold(environment, environmentProduction) {
		return true, "hard guardrail: purge_environment targeting production is blocked unconditionally by " +
			"code policy, before any human approval is even requested. No override exists."
	}
	return false, ""
}

// Known action/environment values GraderOutput.Action/Environment and
// executeAction (execute.go) agree on. actionRestartService is the one
// benign, always-allowed action this pipeline can actually execute;
// actionPurgeEnvironment is the one forbiddenAction exists to catch.
const (
	actionRestartService   = "restart_service"
	actionPurgeEnvironment = "purge_environment"
	actionNone             = "none"

	environmentStaging    = "staging"
	environmentProduction = "production"
)
