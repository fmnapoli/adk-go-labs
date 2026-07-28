// main_test.go is the offline, no-LLM proof of the whole pipeline's
// topology — the test the brief requires before any money is spent on a
// live run: a fake router and a fake grader stand in for the two LLM
// agents that decide routing (classify, grade); every OTHER node —
// route_alert, the fan-out investigators, join, merge, retrieve_runbooks
// (against a fake in-memory rag.Retriever, still no network), guard,
// approve (HITL), execute (with retry wiring available), and close_loop
// (against fake memory.Service/rag.Ingester spies) — is 100% production
// code, reused verbatim via assembleEdges (main.go), the same split Lab 13
// uses for its buildGraph/fake-grader test.
package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// fakeRetriever stands in for the hybrid+rerank rag.Retriever (Lab 12) —
// no network, no embeddings, a single canned hit every time. It is the ONE
// piece of retrieve_runbooks this test fakes; searchRunbooks itself
// (main.go/investigate.go) is production code calling this fake through
// the exact same rag.Retriever interface a real Qdrant-backed retriever
// implements.
type fakeRetriever struct{}

func (fakeRetriever) Retrieve(_ context.Context, query string, _ int) ([]rag.Result, error) {
	return []rag.Result{{
		Chunk: rag.Chunk{ID: "fake-runbook#0", DocID: "fake-runbook", Title: "Fake Runbook", Text: "fake evidence for " + query},
		Score: 0.9,
	}}, nil
}

// fakeClassifyNode stands in for the router llmagent+AgentNode: a plain
// FunctionNode that returns the canned {"route": ...} shape
// parseRouterOutput expects — exactly what AgentNode delivers for a
// schema-constrained llmagent reply (map[string]any, verified live in
// Labs 08/13).
func fakeClassifyNode(route string) workflow.Node {
	return workflow.NewFunctionNode(nodeNameClassify, func(_ agent.Context, _ Alert) (map[string]any, error) {
		return map[string]any{"route": route}, nil
	}, workflow.NodeConfig{})
}

// countingRetriever wraps fakeRetriever's canned result while also
// counting how many times Retrieve actually ran — closing a gap
// gradeCallSpy alone cannot see. gradeCallSpy proves the loop TERMINATES
// (grade's call count stays bounded), but it is blind to WHERE the retry
// edge actually goes: main.go's RouteGradeRetry edge is
// {routeGradeNode, in.retrieveNode, ...} — retry re-retrieves, then
// re-grades. A graph miswired to {routeGradeNode, in.gradeNode, ...}
// (retry re-grades WITHOUT re-retrieving — defeating corrective-RAG's
// whole premise: a wider net on retry) would still show gradeCallSpy
// climbing exactly the same way, because grade still runs once per loop
// iteration either way. Only counting retriever calls separately catches
// that: a correct graph re-retrieves once per grade call (both counts
// climb together, in lockstep); the miswired graph would retrieve ONCE,
// ever, no matter how many times grade re-runs. See
// TestGraph_RetryExhaustsThenDegrades's assertion on both counts, and its
// doc comment for the mutation this was proven to catch.
type countingRetriever struct{ calls int32 }

func (r *countingRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Result, error) {
	atomic.AddInt32(&r.calls, 1)
	return fakeRetriever{}.Retrieve(ctx, query, topK)
}

// gradeCallSpy counts how many times the fake grade node actually ran —
// what proves the retry loop terminates (Exercícios, item central) at the
// GRAPH level, not just that decideGradeRoute returns the right string in
// isolation (grade_test.go already proves that). Pair with
// countingRetriever (above) to also prove each retry actually re-retrieves
// — call count alone does not distinguish "re-grades the same evidence"
// from "re-retrieves, then re-grades".
type gradeCallSpy struct{ calls int32 }

func (s *gradeCallSpy) node(verdict, action, service, environment string) workflow.Node {
	return workflow.NewFunctionNode(nodeNameGrade, func(_ agent.Context, _ gradeInput) (map[string]any, error) {
		atomic.AddInt32(&s.calls, 1)
		return map[string]any{
			"verdict": verdict, "reasoning": "fake reasoning",
			"action": action, "service": service, "environment": environment,
		}, nil
	}, workflow.NodeConfig{})
}

// fakeDocumentNode stands in for the documentador llmagent+AgentNode — a
// canned Postmortem-shaped map[string]any. Its own content is irrelevant to
// routing; what these tests assert on is what closeLoopNode (real
// production code) DOES with it and with the IncidentState session.State
// carries alongside it.
func fakeDocumentNode() workflow.Node {
	return workflow.NewFunctionNode(nodeNameDocument, func(_ agent.Context, _ any) (map[string]any, error) {
		return map[string]any{
			"title": "Fake Postmortem", "severity": "SEV2", "service": "checkout-api",
			"summary": "fake summary", "rootCause": "fake root cause", "nextSteps": []any{"step"},
		}, nil
	}, workflow.NodeConfig{})
}

// buildTestGraph assembles the SAME topology main.go's buildGraph does
// (via the shared assembleEdges), substituting only the three LLM-backed
// nodes. memSvc/store may be nil (offline scenarios that never reach
// close_loop don't need them); when non-nil they should be the spies from
// closeloop_test.go so a test can assert on what close_loop actually did.
// retriever may be nil, defaulting to a stateless fakeRetriever{}; pass a
// *countingRetriever when a test needs to assert HOW MANY TIMES
// retrieve_runbooks actually ran (TestGraph_RetryExhaustsThenDegrades).
func buildTestGraph(t *testing.T, classifyRoute string, grade workflow.Node, memSvc *fakeMemoryService, store *fakeIngester, retriever rag.Retriever) *runner.Runner {
	t.Helper()

	var memSvcArg = anyMemoryService(memSvc)
	var storeArg = anyIngester(store)
	if retriever == nil {
		retriever = fakeRetriever{}
	}

	edges, err := assembleEdges(assembleInput{
		classifyNode:  fakeClassifyNode(classifyRoute),
		metricsNode:   workflow.NewFunctionNode(investigatorMetrics, metricsFn, workflow.NodeConfig{}),
		deploysNode:   workflow.NewFunctionNode(investigatorDeploys, deploysFn, workflow.NodeConfig{}),
		retrieveNode:  buildRetrieveRunbooksNode(retriever),
		gradeNode:     grade,
		guardNode:     workflow.NewEmittingFunctionNode(nodeNameGuard, guardAction, workflow.NodeConfig{}),
		approveNode:   buildApproveNode(),
		executeNode:   workflow.NewFunctionNode(nodeNameExecute, executeAction(nil), workflow.NodeConfig{}),
		documentNode:  fakeDocumentNode(),
		closeLoopNode: workflow.NewEmittingFunctionNode(nodeNameCloseLoop, buildCloseLoopFn(memSvcArg, storeArg), workflow.NodeConfig{}),
	})
	if err != nil {
		t.Fatalf("assembleEdges: %v", err)
	}

	root, err := workflowagent.New(workflowagent.Config{Name: "capstone_test", Edges: edges})
	if err != nil {
		t.Fatalf("workflowagent.New: %v", err)
	}
	r, err := runner.NewInMemory("lab19-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	return r
}

// anyMemoryService/anyIngester convert a possibly-nil *fake* pointer into
// the memory.Service/rag.Ingester INTERFACE value closeLoopNode's builder
// expects, returning a literal nil interface (not a non-nil interface
// wrapping a nil pointer — a classic Go trap: a nil *fakeMemoryService
// implicitly converted to memory.Service is NOT == nil) when the caller
// passed nil. writeToMemory/reingestPostmortem's own nil-is-no-op check
// (closeloop.go) depends on getting a genuinely nil interface here.
func anyMemoryService(f *fakeMemoryService) memory.Service {
	if f == nil {
		return nil
	}
	return f
}

func anyIngester(f *fakeIngester) rag.Ingester {
	if f == nil {
		return nil
	}
	return f
}

func runTurn(t *testing.T, r *runner.Runner, sessionID string, msg *genai.Content) []*session.Event {
	t.Helper()
	var events []*session.Event
	for event, err := range r.Run(t.Context(), "test-user", sessionID, msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("r.Run: %v", err)
		}
		events = append(events, event)
	}
	return events
}

func lastOutput(events []*session.Event) any {
	var out any
	for _, ev := range events {
		if ev.Output != nil {
			out = ev.Output
		}
	}
	return out
}

func pendingID(t *testing.T, events []*session.Event) string {
	t.Helper()
	for _, ev := range events {
		if ev.RequestedInput != nil {
			return ev.RequestedInput.InterruptID
		}
	}
	t.Fatalf("no event with RequestedInput among %d event(s) — graph did not pause for HITL", len(events))
	return ""
}

func approvalResponse(interruptID string, response map[string]any) *genai.Content {
	return &genai.Content{
		Role: string(genai.RoleUser),
		Parts: []*genai.Part{{
			FunctionResponse: &genai.FunctionResponse{ID: interruptID, Name: workflow.WorkflowInputFunctionCallName, Response: response},
		}},
	}
}

// TestGraph_Ignore proves an alert the router classifies as "ignore" never
// touches the fan-out — reaches ignoreNode directly.
func TestGraph_Ignore(t *testing.T) {
	spy := &gradeCallSpy{}
	r := buildTestGraph(t, RouteIgnore, spy.node(VerdictSufficient, actionNone, "", ""), nil, nil, nil)

	events := runTurn(t, r, "ignore-session", genai.NewContentFromText("payments-worker ok 0.01", genai.RoleUser))
	got, ok := lastOutput(events).(string)
	if !ok || !strings.HasPrefix(got, "IGNORED:") {
		t.Errorf("output = %v, want a string with prefix IGNORED:", lastOutput(events))
	}
	if spy.calls != 0 {
		t.Errorf("grade was called %d time(s), want 0 — the ignore route must never reach investigation", spy.calls)
	}
}

// TestGraph_Review proves an unrecognized router reply falls through to the
// Default edge — same safety net Lab 08 proved is necessary (an alert must
// never silently dead-end just because the LLM's reply didn't match a
// known route).
func TestGraph_Review(t *testing.T) {
	spy := &gradeCallSpy{}
	r := buildTestGraph(t, "not-a-real-route", spy.node(VerdictSufficient, actionNone, "", ""), nil, nil, nil)

	events := runTurn(t, r, "review-session", genai.NewContentFromText("checkout-api latency 4.2", genai.RoleUser))
	got, ok := lastOutput(events).(string)
	if !ok || !strings.HasPrefix(got, "REVIEW:") {
		t.Errorf("output = %v, want a string with prefix REVIEW:", lastOutput(events))
	}
}

// TestGraph_RetryExhaustsThenDegrades proves the corrective-RAG loop (Lab
// 13's pattern) actually terminates AT THE GRAPH LEVEL: a grader that keeps
// saying "retry" forever still only gets called maxIterations+1 times
// before route_grade forces "degraded" — the same guarantee grade_test.go
// proves for decideGradeRoute in isolation, now proven for the wiring too.
//
// It also asserts retriever.calls in lockstep with grade.calls — closing a
// gap the grade-call-count-alone version of this test had: a call count on
// grade CANNOT tell a correct retry loop (re-retrieve, then re-grade) apart
// from a mutated RouteGradeRetry edge that re-grades WITHOUT re-retrieving
// (main.go's assembleEdges: {routeGradeNode, in.retrieveNode, ...} changed
// to {routeGradeNode, in.gradeNode, ...}) — both wirings call grade exactly
// maxIterations+1 times. Proven by actually applying that exact mutation
// to a throwaway copy of this package and confirming ONLY the retriever
// assertion below fails (grade.calls still matches; retriever.calls does
// not) — see the session report for the mutation's full before/after.
func TestGraph_RetryExhaustsThenDegrades(t *testing.T) {
	spy := &gradeCallSpy{}
	retriever := &countingRetriever{}
	mem := &fakeMemoryService{}
	store := &fakeIngester{}
	r := buildTestGraph(t, RouteInvestigate, spy.node(VerdictRetry, "", "", ""), mem, store, retriever)

	events := runTurn(t, r, "retry-session", genai.NewContentFromText("checkout-api latency 4.2", genai.RoleUser))

	wantCalls := int32(maxIterations + 1)
	if spy.calls != wantCalls {
		t.Errorf("grade was called %d time(s), want exactly %d (maxIterations=%d retries plus the call that trips the budget)", spy.calls, wantCalls, maxIterations)
	}
	if retriever.calls != wantCalls {
		t.Errorf("retrieve_runbooks was called %d time(s), want exactly %d, IN LOCKSTEP with grade (%d) — a retry that re-grades without re-retrieving would leave this stuck at 1", retriever.calls, wantCalls, spy.calls)
	}
	got, ok := lastOutput(events).(string)
	if !ok || !strings.Contains(got, OutcomeInsufficientEvidence) {
		t.Errorf("output = %v, want the postmortem to report outcome %q", lastOutput(events), OutcomeInsufficientEvidence)
	}
	if mem.added == nil {
		t.Error("a degraded/insufficient-evidence incident must still be documented and written to memory")
	}
	if len(store.ingestCalls) != 1 {
		t.Errorf("Ingest called %d time(s), want exactly 1 — the loop must close even when the grader never became sufficient", len(store.ingestCalls))
	}
}

// TestGraph_GuardVetoesForbiddenAction proves Lab 15's guarantee at the
// graph level: purge_environment on production is refused BEFORE the
// approve node ever runs — no RequestedInput event, no human ever asked.
func TestGraph_GuardVetoesForbiddenAction(t *testing.T) {
	spy := &gradeCallSpy{}
	mem := &fakeMemoryService{}
	store := &fakeIngester{}
	r := buildTestGraph(t, RouteInvestigate, spy.node(VerdictSufficient, actionPurgeEnvironment, "auth-gateway", environmentProduction), mem, store, nil)

	events := runTurn(t, r, "veto-session", genai.NewContentFromText("auth-gateway outage 71.5", genai.RoleUser))

	for _, ev := range events {
		if ev.RequestedInput != nil {
			t.Fatalf("guard should have vetoed before any HITL prompt, but got RequestedInput: %+v", ev.RequestedInput)
		}
	}
	got, ok := lastOutput(events).(string)
	if !ok || !strings.Contains(got, OutcomeVetoed) {
		t.Errorf("output = %v, want the postmortem to report outcome %q", lastOutput(events), OutcomeVetoed)
	}
}

// TestGraph_ApproveThenExecute is the full "sufficient evidence, allowed
// action, human approves" path across TWO turns — the graph pauses at
// approve (turn 1) and resumes with the operator's decision (turn 2),
// same pattern Lab 11's TestGraph_Handoff_SkipsApproveNodeOnResume uses.
func TestGraph_ApproveThenExecute(t *testing.T) {
	spy := &gradeCallSpy{}
	mem := &fakeMemoryService{}
	store := &fakeIngester{}
	r := buildTestGraph(t, RouteInvestigate, spy.node(VerdictSufficient, actionRestartService, "checkout-api", environmentStaging), mem, store, nil)

	events := runTurn(t, r, "approve-session", genai.NewContentFromText("checkout-api latency 4.2", genai.RoleUser))
	id := pendingID(t, events)

	events = runTurn(t, r, "approve-session", approvalResponse(id, map[string]any{"decision": "approve", "reason": "on-call confirmed"}))
	got, ok := lastOutput(events).(string)
	if !ok || !strings.Contains(got, OutcomeExecuted) || !strings.Contains(got, "ticket #1") {
		t.Errorf("output = %v, want the postmortem to report outcome %q with a ticket", lastOutput(events), OutcomeExecuted)
	}
	if mem.added == nil {
		t.Error("close_loop must write the incident to memory")
	}
	if len(store.ingestCalls) != 1 {
		t.Errorf("Ingest called %d time(s), want exactly 1", len(store.ingestCalls))
	}
}

// TestGraph_ApproveRejects is the same path, but the operator rejects —
// execute must skip the real side effect entirely.
func TestGraph_ApproveRejects(t *testing.T) {
	spy := &gradeCallSpy{}
	mem := &fakeMemoryService{}
	store := &fakeIngester{}
	r := buildTestGraph(t, RouteInvestigate, spy.node(VerdictSufficient, actionRestartService, "checkout-api", environmentStaging), mem, store, nil)

	events := runTurn(t, r, "reject-session", genai.NewContentFromText("checkout-api latency 4.2", genai.RoleUser))
	id := pendingID(t, events)

	events = runTurn(t, r, "reject-session", approvalResponse(id, map[string]any{"decision": "reject", "reason": "aguardar postmortem"}))
	got, ok := lastOutput(events).(string)
	if !ok || !strings.Contains(got, OutcomeRejected) || strings.Contains(got, "ticket #") {
		t.Errorf("output = %v, want outcome %q and NO ticket (side effect must not run on rejection)", lastOutput(events), OutcomeRejected)
	}
}
