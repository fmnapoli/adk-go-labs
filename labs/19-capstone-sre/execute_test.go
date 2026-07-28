package main

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// runIncidentGraph builds a tiny offline graph — Start → seed (returns a
// canned IncidentState, ignoring the raw console input) → node — and runs
// it once via runner.NewInMemory, same no-LLM pattern every graph-level
// test in this module uses (Lab 08/09/11/13's TestGraph_*).
func runIncidentGraph(t *testing.T, node workflow.Node, seed IncidentState) (IncidentState, []error) {
	t.Helper()

	seedNode := workflow.NewFunctionNode("seed", func(_ agent.Context, _ string) (IncidentState, error) {
		return seed, nil
	}, workflow.NodeConfig{})

	root, err := workflowagent.New(workflowagent.Config{
		Name:  "exec_test",
		Edges: workflow.Chain(workflow.Start, seedNode, node),
	})
	if err != nil {
		t.Fatalf("workflowagent.New: %v", err)
	}
	r, err := runner.NewInMemory("lab19-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	msg := &genai.Content{Parts: []*genai.Part{{Text: "x"}}}
	var lastOutput any
	var errs []error
	for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if event.Output != nil {
			lastOutput = event.Output
		}
	}

	st, ok := lastOutput.(IncidentState)
	if !ok && len(errs) == 0 {
		t.Fatalf("last output = %v (%T), want IncidentState", lastOutput, lastOutput)
	}
	return st, errs
}

// TestExecuteAction_SkipsWhenNotApprovedOrVetoed proves the executor never
// performs the side effect unless GuardDecision allowed it AND
// ApprovalDecision is exactly "approve" — the denial and veto paths of
// Lab 11/15 both have to reach this node safely.
func TestExecuteAction_SkipsWhenNotApprovedOrVetoed(t *testing.T) {
	tests := []struct {
		name    string
		seed    IncidentState
		wantSub string
	}{
		{
			name:    "vetoed by guardrail",
			seed:    IncidentState{GuardDecision: RouteGuardVetoed, GuardReason: "hard guardrail: no override exists", Action: actionPurgeEnvironment},
			wantSub: "vetoed by guardrail",
		},
		{
			name:    "rejected by operator",
			seed:    IncidentState{GuardDecision: RouteGuardAllowed, ApprovalDecision: string(DecisionReject), ApprovalReason: "aguardar postmortem", Action: actionRestartService},
			wantSub: "decision=reject",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			node := workflow.NewFunctionNode(nodeNameExecute, executeAction(nil), workflow.NodeConfig{})
			st, errs := runIncidentGraph(t, node, tc.seed)
			if len(errs) != 0 {
				t.Fatalf("run produced errors: %v", errs)
			}
			if got := st.ExecutionDetail; !strings.Contains(got, tc.wantSub) {
				t.Errorf("ExecutionDetail = %q, want it to contain %q", got, tc.wantSub)
			}
		})
	}
}

// TestExecuteAction_RetryConverges is this lab's version of Lab 14's
// "flaky dependency, DefaultRetryConfig-with-classifyExecErr converges"
// test: the executor fails twice (ErrTransientExecution) then succeeds. It
// asserts BOTH that the run converges (Lab 14's lesson) AND that the real
// side effect fired exactly ONCE despite THREE function-body invocations
// (Lab 14 Exercise 3's lesson — the one the brief says this executor must
// not repeat).
func TestExecuteAction_RetryConverges(t *testing.T) {
	rc := workflow.DefaultRetryConfig()
	rc.ShouldRetry = classifyExecErr
	rc.InitialDelay = 1
	rc.MaxDelay = 1
	rc.MaxAttempts = 5

	node := workflow.NewFunctionNode(nodeNameExecute, executeAction(flakyNTimes(2)), workflow.NodeConfig{RetryConfig: rc})
	seed := IncidentState{GuardDecision: RouteGuardAllowed, ApprovalDecision: string(DecisionApprove), Action: actionRestartService, TargetService: "checkout-api", TargetEnvironment: environmentStaging}

	st, errs := runIncidentGraph(t, node, seed)
	if len(errs) != 0 {
		t.Fatalf("run produced errors, want it to converge by attempt 3: %v", errs)
	}
	if !strings.Contains(st.ExecutionDetail, "succeeded on attempt 3") {
		t.Errorf("ExecutionDetail = %q, want it to report succeeding on attempt 3", st.ExecutionDetail)
	}
	if !strings.Contains(st.ExecutionDetail, "ticket #1") {
		t.Errorf("ExecutionDetail = %q, want exactly ticket #1 — two failed attempts must NOT have issued tickets of their own", st.ExecutionDetail)
	}
}

// TestExecuteAction_ShouldRetryRefusesPermanentError proves classifyExecErr
// actually distinguishes the two error kinds: retrying
// ErrPermanentExecution can never succeed, so ShouldRetry must return false
// and the run must fail on the FIRST attempt, not burn through MaxAttempts.
func TestExecuteAction_ShouldRetryRefusesPermanentError(t *testing.T) {
	rc := workflow.DefaultRetryConfig()
	rc.ShouldRetry = classifyExecErr
	rc.InitialDelay = 1
	rc.MaxDelay = 1
	rc.MaxAttempts = 5

	node := workflow.NewFunctionNode(nodeNameExecute, executeAction(alwaysPermanentFailure), workflow.NodeConfig{RetryConfig: rc})
	seed := IncidentState{GuardDecision: RouteGuardAllowed, ApprovalDecision: string(DecisionApprove), Action: actionRestartService}

	_, errs := runIncidentGraph(t, node, seed)
	if len(errs) == 0 {
		t.Fatal("run succeeded, want it to fail on a permanent error")
	}
	if !errors.Is(errs[0], ErrPermanentExecution) {
		t.Errorf("err = %v, want errors.Is(err, ErrPermanentExecution)", errs[0])
	}
}

// TestExecuteAction_IdempotentReplay calls the SAME built node function
// twice with the SAME agent.Context (same InvocationID, same session) —
// simulating what a second activation of this node within one invocation
// would see (a retry, or a re-entrant resume) — and asserts the SECOND call
// replays the recorded ledger entry instead of running the side effect
// again.
func TestExecuteAction_IdempotentReplay(t *testing.T) {
	var firstDetail, secondDetail string

	fn := executeAction(nil)
	probe := workflow.NewFunctionNode("probe", func(ctx agent.Context, st IncidentState) (IncidentState, error) {
		first, err := fn(ctx, st)
		if err != nil {
			return IncidentState{}, err
		}
		firstDetail = first.ExecutionDetail

		second, err := fn(ctx, first)
		if err != nil {
			return IncidentState{}, err
		}
		secondDetail = second.ExecutionDetail
		return second, nil
	}, workflow.NodeConfig{})

	seed := IncidentState{GuardDecision: RouteGuardAllowed, ApprovalDecision: string(DecisionApprove), Action: actionRestartService, TargetService: "checkout-api", TargetEnvironment: environmentStaging}
	_, errs := runIncidentGraph(t, probe, seed)
	if len(errs) != 0 {
		t.Fatalf("run produced errors: %v", errs)
	}

	if !strings.Contains(firstDetail, "ticket #1") {
		t.Fatalf("first call ExecutionDetail = %q, want ticket #1", firstDetail)
	}
	if !strings.Contains(secondDetail, "ticket #1") {
		t.Errorf("second call ExecutionDetail = %q, want it to still report ticket #1 (replayed, not re-executed)", secondDetail)
	}
	if !strings.Contains(secondDetail, "idempotent replay") {
		t.Errorf("second call ExecutionDetail = %q, want it to say so explicitly", secondDetail)
	}
}
