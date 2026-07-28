// Lab 19 — Capstone SRE. This lab introduces no new ADK concept: it forces
// everything Labs 01-18 taught into one graph that has to actually work
// together, end to end, and closes the course's own knowledge loop — the
// postmortem this pipeline generates is reingested into the same corpus the
// pipeline searches, so the NEXT triage starts one incident richer than the
// last. See README.md's traceability table for exactly which lab taught
// which stage.
//
//	alert → router LLM (Lab 08) → fan-out metrics/deploys (Lab 09)
//	      → join → merge → retrieve runbooks, hybrid+rerank (Lab 12)
//	      → grade — sufficient evidence, or re-search (Lab 13's corrective-RAG loop)
//	      → guard — vetoes a forbidden action in code (Lab 15)
//	      → approve — HITL checkpoint (Lab 11)
//	      → execute — idempotent, retried (Lab 14)
//	      → document — OutputSchema postmortem (Lab 02)
//	      → close the loop: memory.Service (Lab 04) + Qdrant reingest (Lab 05/12)
//
// Three subcommands, same pattern as Labs 05/12/13:
//
//	go run ./labs/19-capstone-sre ingest
//	  Loads the Lab 05 corpus into this lab's own Qdrant collection.
//
//	go run ./labs/19-capstone-sre console
//	  Runs the pipeline interactively. An alert is "service message
//	  errorRatePct" (Lab 07/08's format), e.g. "checkout-api latency 4.2".
//	  The HITL checkpoint pauses/resumes within this one process, same as
//	  Lab 11's console mode.
//
//	go run ./labs/19-capstone-sre resume <session-id>
//	  Lab 11's minimal resume driver, restated: no launcher in reference/adk-go
//	  accepts resuming a session by ID, so this is the only way to prove a
//	  paused HITL checkpoint survives killing the process and starting a new
//	  one — required for ADK_LAB_SESSION=sqlite durability.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/glebarez/sqlite"
	"google.golang.org/genai"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	// corpusDir reuses the Lab 05 corpus — this lab has no runbooks of its
	// own, only a pipeline that searches (and, on every close, adds to) the
	// same one.
	corpusDir = "labs/05-rag-fundamentos/corpus"

	// collectionName scopes this lab inside the Qdrant container shared with
	// Labs 05/12/13 (same docker-compose.yml).
	collectionName = "adk_labs_19_runbooks"

	embeddingDims          = 768
	sectionChunkerMaxRunes = 1500
	rerankBatch            = 10
	rerankOverFetch        = 10

	dbPath = "./data/capstone.db"

	resumeAppName = "capstone_resume"
	resumeUserID  = "sre_operator"

	nodeNameParse      = "parse"
	nodeNameClassify   = "classify"
	nodeNameRoute      = "route_alert"
	nodeNameIgnore     = "ignore"
	nodeNameReview     = "review"
	nodeNameJoin       = "join"
	nodeNameMerge      = "merge_findings"
	nodeNameRetrieve   = "retrieve_runbooks"
	nodeNameGrade      = "grade"
	nodeNameRouteGrade = "route_grade"
	nodeNameGuard      = "guard"
	nodeNameApprove    = "approve"
	nodeNameExecute    = "execute"
	nodeNameDocument   = "document"
	nodeNameCloseLoop  = "close_loop"

	routerAgentName   = "router"
	graderAgentName   = "grade"
	documentAgentName = "document"
)

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "ingest" {
		if err := runIngest(ctx); err != nil {
			log.Fatalf("ingest failed: %v", err)
		}
		return
	}

	m := labkit.MustModel(ctx)

	retriever, store, err := buildRetriever(ctx, m)
	if err != nil {
		log.Fatalf("failed to build retriever: %v", err)
	}
	if err := store.EnsureCollection(ctx); err != nil {
		log.Fatalf("Qdrant não respondeu (%v). Rode `make infra-up` e `go run ./labs/19-capstone-sre ingest`.", err)
	}

	memSvc := memory.InMemoryService()

	execFail := flakyNTimes(execFlakeCountFromEnv())

	edges, subAgents, err := buildGraph(m, retriever, memSvc, store, execFail)
	if err != nil {
		log.Fatalf("failed to build graph: %v", err)
	}

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "capstone_sre",
		Description: "End-to-end SRE incident triage: route, investigate, grade evidence, guard, approve, execute, document, close the loop.",
		Edges:       edges,
		SubAgents:   subAgents,
	})
	if err != nil {
		log.Fatalf("failed to create workflow agent: %v", err)
	}

	svc, err := newSessionService()
	if err != nil {
		log.Fatalf("failed to create session service: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "resume" {
		runResume(ctx, svc, root, os.Args[2:])
		return
	}

	config := &launcher.Config{SessionService: svc, MemoryService: memSvc, AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// buildGraph wires the full pipeline. Split out of main so main_test.go can
// build the SAME edge shape with fake router/grade/document nodes standing
// in for the three LLM agents — same reasoning as Lab 13's buildGraph.
func buildGraph(m model.LLM, retriever rag.Retriever, memSvc memory.Service, store rag.Ingester, execFail func(attempt int) error) ([]workflow.Edge, []agent.Agent, error) {
	router, err := llmagent.New(llmagent.Config{
		Name:         routerAgentName,
		Model:        m,
		Mode:         llmagent.ModeSingleTurn,
		Description:  "Classifies an SRE alert as worth investigating or safe to ignore.",
		Instruction:  routerInstruction,
		OutputSchema: routerOutputSchema(),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create router agent: %w", err)
	}
	classifyNode, err := workflow.NewAgentNode(router, workflow.NodeConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("create classify node: %w", err)
	}

	grader, err := llmagent.New(llmagent.Config{
		Name:         graderAgentName,
		Model:        m,
		Mode:         llmagent.ModeSingleTurn,
		Description:  "Judges whether investigation findings and runbook evidence are sufficient to recommend a remediation action.",
		Instruction:  graderInstruction,
		OutputSchema: graderOutputSchema(),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create grader agent: %w", err)
	}
	gradeNode, err := workflow.NewAgentNode(grader, workflow.NodeConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("create grade node: %w", err)
	}

	documentAgent, err := llmagent.New(llmagent.Config{
		Name:         documentAgentName,
		Model:        m,
		Mode:         llmagent.ModeSingleTurn,
		Description:  "Writes a structured postmortem from the incident's full trail: alert, findings, evidence, verdict, guard/approval/execution outcome.",
		Instruction:  documentInstruction,
		OutputSchema: postmortemSchema(),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create document agent: %w", err)
	}
	documentNode, err := workflow.NewAgentNode(documentAgent, workflow.NodeConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("create document node: %w", err)
	}

	edges, err := assembleEdges(assembleInput{
		classifyNode:  classifyNode,
		metricsNode:   workflow.NewFunctionNode(investigatorMetrics, metricsFn, workflow.NodeConfig{}),
		deploysNode:   workflow.NewFunctionNode(investigatorDeploys, deploysFn, workflow.NodeConfig{}),
		retrieveNode:  buildRetrieveRunbooksNode(retriever),
		gradeNode:     gradeNode,
		guardNode:     workflow.NewEmittingFunctionNode(nodeNameGuard, guardAction, workflow.NodeConfig{}),
		approveNode:   buildApproveNode(),
		executeNode:   workflow.NewFunctionNode(nodeNameExecute, executeAction(execFail), buildExecuteNodeConfig()),
		documentNode:  documentNode,
		closeLoopNode: workflow.NewEmittingFunctionNode(nodeNameCloseLoop, buildCloseLoopFn(memSvc, store), workflow.NodeConfig{}),
	})
	if err != nil {
		return nil, nil, err
	}

	return edges, []agent.Agent{router, grader, documentAgent}, nil
}

// assembleInput carries the pre-built nodes assembleEdges wires together —
// separated from buildGraph so main_test.go's buildFakeGraphEdges can reuse
// assembleEdges verbatim, substituting only classifyNode/gradeNode/documentNode.
type assembleInput struct {
	classifyNode  workflow.Node
	metricsNode   workflow.Node
	deploysNode   workflow.Node
	retrieveNode  workflow.Node
	gradeNode     workflow.Node
	guardNode     workflow.Node
	approveNode   workflow.Node
	executeNode   workflow.Node
	documentNode  workflow.Node
	closeLoopNode workflow.Node
}

func assembleEdges(in assembleInput) ([]workflow.Edge, error) {
	parseNode := workflow.NewFunctionNode(nodeNameParse, parseFn, workflow.NodeConfig{})
	routeNode := workflow.NewEmittingFunctionNode(nodeNameRoute, routeAlert, workflow.NodeConfig{})
	ignoreNode := workflow.NewEmittingFunctionNode(nodeNameIgnore, func(_ agent.Context, a Alert, _ func(*session.Event) error) (string, error) {
		return renderIgnore(a), nil
	}, workflow.NodeConfig{})
	reviewNode := workflow.NewEmittingFunctionNode(nodeNameReview, func(_ agent.Context, a Alert, _ func(*session.Event) error) (string, error) {
		return renderReview(a), nil
	}, workflow.NodeConfig{})
	joinNode := workflow.NewJoinNode(nodeNameJoin)
	mergeNode := workflow.NewFunctionNode(nodeNameMerge, mergeFn, workflow.NodeConfig{})
	routeGradeNode := workflow.NewEmittingFunctionNode(nodeNameRouteGrade, routeGrade, workflow.NodeConfig{})

	edges := workflow.Concat(
		workflow.Chain(workflow.Start, parseNode, in.classifyNode, routeNode),
		[]workflow.Edge{
			{From: routeNode, To: ignoreNode, Route: workflow.StringRoute(RouteIgnore)},
			{From: routeNode, To: in.metricsNode, Route: workflow.StringRoute(RouteInvestigate)},
			{From: routeNode, To: in.deploysNode, Route: workflow.StringRoute(RouteInvestigate)},
			{From: routeNode, To: reviewNode, Route: workflow.Default},
		},
		[]workflow.Edge{
			{From: in.metricsNode, To: joinNode},
			{From: in.deploysNode, To: joinNode},
		},
		workflow.Chain(joinNode, mergeNode, in.retrieveNode, in.gradeNode, routeGradeNode),
		[]workflow.Edge{
			{From: routeGradeNode, To: in.guardNode, Route: workflow.StringRoute(RouteGradeSufficient)},
			{From: routeGradeNode, To: in.retrieveNode, Route: workflow.StringRoute(RouteGradeRetry)},
			// No explicit StringRoute(RouteGradeDegraded) edge: the engine
			// rejects two edges between the same (From, To) pair even with
			// different routes ("duplicate edge"), so — same choice Lab 13
			// makes for its own answer_degraded edge (main.go's buildGraph:
			// no StringRoute(RouteAnswerDegraded) edge exists there either)
			// — Default is the ONLY edge into documentNode from here, and it
			// absorbs BOTH "degraded" (decideGradeRoute's explicit exhausted-
			// budget/malformed-verdict answer) and any route string that
			// matches nothing else. There is nothing left over for a missing
			// Default to silently dead-end on: routeGrade's own switch
			// (main.go) already returns an error for a route decideGradeRoute
			// could not have produced, so Default here is purely the
			// catch-all Lab 08 proved a graph must always have.
			{From: routeGradeNode, To: in.documentNode, Route: workflow.Default},
		},
		[]workflow.Edge{
			{From: in.guardNode, To: in.approveNode, Route: workflow.StringRoute(RouteGuardAllowed)},
			// Same reasoning as above: guardAction only ever emits "allowed"
			// or "vetoed" (forbiddenAction, guard.go, is a total bool), so
			// Default is the single edge absorbing "vetoed" here — adding a
			// second, explicit StringRoute(RouteGuardVetoed) edge to the SAME
			// documentNode would be the identical "duplicate edge" the engine
			// rejects.
			{From: in.guardNode, To: in.documentNode, Route: workflow.Default},
		},
		workflow.Chain(in.approveNode, in.executeNode, in.documentNode, in.closeLoopNode),
	)
	return edges, nil
}

// --- node bodies (production) -------------------------------------------

func parseFn(ctx agent.Context, raw string) (Alert, error) {
	a, err := parseAlert(raw)
	if err != nil {
		return Alert{}, err
	}
	if err := setIncidentState(ctx, IncidentState{Alert: a}); err != nil {
		return Alert{}, fmt.Errorf("parse: stash incident state: %w", err)
	}
	return a, nil
}

func routeAlert(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
	route := parseRouterOutput(in)
	st, _ := getIncidentState(ctx)
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route}
	ev.Output = st.Alert
	return nil, emit(ev)
}

func metricsFn(_ agent.Context, a Alert) (Finding, error) {
	return investigateMetrics(a.Service), nil
}

func deploysFn(_ agent.Context, a Alert) (Finding, error) {
	return investigateDeploys(a.Service), nil
}

func mergeFn(ctx agent.Context, gathered map[string]any) (IncidentState, error) {
	st, ok := getIncidentState(ctx)
	if !ok {
		return IncidentState{}, fmt.Errorf("merge: no incident state for invocation %s (parse must run first)", ctx.InvocationID())
	}
	findings, err := findingsFromJoin(gathered)
	if err != nil {
		return IncidentState{}, fmt.Errorf("merge: %w", err)
	}
	st.Findings = findings
	if err := setIncidentState(ctx, st); err != nil {
		return IncidentState{}, fmt.Errorf("merge: save incident state: %w", err)
	}
	return st, nil
}

// gradeInput is what the "retrieve_runbooks" node hands to the grader
// agent — JSON-marshaled automatically (workflow/agent_node.go's default
// branch for a plain struct), same pattern as Lab 13's gradeInput.
type gradeInput struct {
	Alert          Alert
	Findings       []Finding
	RunbookQuery   string       `json:"runbookQuery"`
	RunbookResults []rag.Result `json:"runbookResults"`
}

func buildRetrieveRunbooksNode(retriever rag.Retriever) *workflow.FunctionNode {
	return workflow.NewFunctionNode(nodeNameRetrieve, func(ctx agent.Context, st IncidentState) (gradeInput, error) {
		query := runbookQuery(st.Alert)
		topK := nextTopK(st.Iteration)
		results, err := searchRunbooks(ctx, retriever, query, topK)
		if err != nil {
			return gradeInput{}, fmt.Errorf("retrieve_runbooks: %w", err)
		}
		st.RunbookQuery = query
		st.RunbookResults = results
		if err := setIncidentState(ctx, st); err != nil {
			return gradeInput{}, fmt.Errorf("retrieve_runbooks: save incident state: %w", err)
		}
		return gradeInput{Alert: st.Alert, Findings: st.Findings, RunbookQuery: query, RunbookResults: results}, nil
	}, workflow.NodeConfig{})
}

func routeGrade(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
	out := parseGraderOutput(in)

	st, ok := getIncidentState(ctx)
	if !ok {
		// Defensive, same posture as Lab 13's routeGrade: no incident state
		// here means something upstream is broken. Treat it as "budget
		// already spent" rather than silently granting a fresh budget.
		st = IncidentState{Iteration: maxIterations}
	}
	st.Verdict = out.Verdict
	st.Reasoning = out.Reasoning

	route := decideGradeRoute(out.Verdict, st.Iteration, maxIterations)

	switch route {
	case RouteGradeRetry:
		st.Iteration++
	case RouteGradeSufficient:
		st.Action = out.Action
		st.TargetService = out.Service
		st.TargetEnvironment = out.Environment
	case RouteGradeDegraded:
		// nothing extra to record — Verdict/Reasoning above already capture
		// why.
	default:
		return nil, fmt.Errorf("route_grade: decideGradeRoute returned unrecognized route %q", route)
	}

	if err := setIncidentState(ctx, st); err != nil {
		return nil, fmt.Errorf("route_grade: save incident state: %w", err)
	}

	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route}
	ev.Output = st
	return nil, emit(ev)
}

func guardAction(ctx agent.Context, st IncidentState, emit func(*session.Event) error) (any, error) {
	forbidden, reason := forbiddenAction(st.Action, st.TargetEnvironment)
	route := RouteGuardAllowed
	st.GuardDecision = RouteGuardAllowed
	if forbidden {
		route = RouteGuardVetoed
		st.GuardDecision = RouteGuardVetoed
		st.GuardReason = reason
	}
	if err := setIncidentState(ctx, st); err != nil {
		return nil, fmt.Errorf("guard: save incident state: %w", err)
	}
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route}
	ev.Output = st
	return nil, emit(ev)
}

// buildApproveNode wires the HITL checkpoint. This lab hardcodes
// RerunOnResume: &true (re-entry) — the ONE deliberate divergence from Lab
// 11's own default (handoff), for a reason specific to this pipeline's
// shape, found by actually running both modes end to end, not assumed:
//
// In HANDOFF mode, workflow.Resume hands the validated resume response
// straight to the NEXT node as the approve node's Output, bypassing
// whatever approveFn itself would have returned (Lab 11's main.go comment
// on approveFn; verified against resume.go). That substituted value is
// shaped like the RESUME RESPONSE (here, an Approval — decision/reason),
// never like this pipeline's IncidentState (Action, TargetService, guard
// outcome, evidence, ...) — and execute (execute.go) needs that whole
// state, not just the human's decision. Session state cannot fill the gap
// either: it was tried first, and running it end to end (not any offline
// test — the graph tests never exercised a real two-r.Run pause/resume
// against this specific manually-emitting node shape) showed that BOTH
// ctx.Session().State() and ctx.State() lose a value written inside an
// EmittingFunctionNode's body across that boundary, because the delta each
// one accumulates on ctx.Actions() is never attached to the event the node
// manually builds and passes to emit() — only what's ON that event
// survives being replayed after reload.
//
// RE-ENTRY sidesteps the whole problem: approveFn reactivates from scratch
// on resume, with its ORIGINAL typed input (the SAME IncidentState guard
// emitted) handed to it again by the engine itself — no hand-rolled
// state-recovery needed. The cost, per the brief: re-entry repeats
// whatever ran again, so approveFn itself must stay side-effect-free (it
// is — parsing/validating a response, nothing else), and — the guarantee
// this lab's executor exists to prove — DOWNSTREAM re-activation must be
// idempotent. See execute.go's executionKey.
func buildApproveNode() *workflow.FunctionNode {
	rerun := true
	return workflow.NewEmittingFunctionNode[IncidentState, IncidentState](nodeNameApprove, approveFn,
		workflow.NodeConfig{RerunOnResume: &rerun})
}

func approveFn(ctx agent.Context, st IncidentState, emit func(*session.Event) error) (IncidentState, error) {
	reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		InterruptID:    "approve_action-" + ctx.InvocationID(),
		Message:        fmt.Sprintf("Approve %q on %s (%s)? Reason: %s", st.Action, st.TargetService, st.TargetEnvironment, st.Reasoning),
		Payload:        st,
		ResponseSchema: approvalResponseSchema,
	})
	if err != nil {
		return IncidentState{}, err
	}

	approval, err := parseApproval(reply)
	if err != nil {
		return IncidentState{}, err
	}
	if approval.Reason == "" {
		approval.Reason = "no reason given"
	}
	st.ApprovalDecision = string(approval.Decision)
	st.ApprovalReason = approval.Reason
	return st, nil
}

// buildExecuteNodeConfig wires RetryConfig for the executor — same
// "DefaultRetryConfig() then override ShouldRetry" pattern Lab 14
// recommends. Tuned shorter than Lab 14's own "tuned" mode on purpose: the
// live end-to-end runs in this lab's verification should not need to wait
// out multi-second exponential backoff to see a demo failure converge.
func buildExecuteNodeConfig() workflow.NodeConfig {
	rc := workflow.DefaultRetryConfig()
	rc.ShouldRetry = classifyExecErr
	rc.MaxAttempts = 4
	rc.InitialDelay = 20 * time.Millisecond
	rc.MaxDelay = 200 * time.Millisecond
	rc.BackoffFactor = 2.0
	rc.Jitter = 0.2
	return workflow.NodeConfig{RetryConfig: rc}
}

func buildCloseLoopFn(memSvc memory.Service, store rag.Ingester) func(agent.Context, any, func(*session.Event) error) (string, error) {
	return func(ctx agent.Context, in any, _ func(*session.Event) error) (string, error) {
		p, err := parsePostmortem(in)
		if err != nil {
			return "", fmt.Errorf("close_loop: %w", err)
		}
		st, _ := getIncidentState(ctx)
		p.Action = st.Action
		p.ActionOutcome = actionOutcome(st)
		p.Detail = st.ExecutionDetail

		if err := writeToMemory(ctx, memSvc, ctx.Session()); err != nil {
			return "", fmt.Errorf("close_loop: %w", err)
		}
		if err := reingestPostmortem(ctx, store, ctx.InvocationID(), p); err != nil {
			return "", fmt.Errorf("close_loop: %w", err)
		}
		return renderPostmortem(p), nil
	}
}

func actionOutcome(st IncidentState) string {
	switch {
	case st.GuardDecision == RouteGuardVetoed:
		return OutcomeVetoed
	case st.Action == "":
		return OutcomeInsufficientEvidence
	case st.ApprovalDecision == string(DecisionReject):
		return OutcomeRejected
	default:
		return OutcomeExecuted
	}
}

// --- router LLM instruction/schema --------------------------------------

const routerInstruction = `You triage SRE alerts for an on-call rotation.
You receive an alert as JSON with fields "Service", "Message" and
"ErrorRatePct" (a percentage). Decide whether this alert deserves a full
investigation:

- If Service is NOT one of checkout-api, payments-worker, search-indexer,
  auth-gateway: answer "investigate" (unknown service — no baseline exists
  to safely ignore it).
- Else if ErrorRatePct >= 1.0: answer "investigate".
- Else: answer "ignore".

Respond ONLY via the required JSON schema.`

func routerOutputSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"route": {
				Type:        genai.TypeString,
				Enum:        []string{RouteInvestigate, RouteIgnore},
				Description: "investigate: this alert deserves a full investigation. ignore: safe to treat as noise.",
			},
		},
		Required: []string{"route"},
	}
}

func parseRouterOutput(in any) string {
	var route string
	switch v := in.(type) {
	case map[string]any:
		route, _ = v["route"].(string)
	case string:
		route = v
	}
	switch route {
	case RouteInvestigate, RouteIgnore:
		return route
	default:
		return "unrecognized"
	}
}

func renderIgnore(a Alert) string {
	return fmt.Sprintf("IGNORED: %s treated as noise (%.1f%% error rate) — router judged investigation unnecessary", a.Service, a.ErrorRatePct)
}

func renderReview(a Alert) string {
	return fmt.Sprintf("REVIEW: %s reached the Default fallback route (router reply matched no known route)", a.Service)
}

// --- grader LLM instruction/schema --------------------------------------

const graderInstruction = `You are a strict evidence grader for an SRE incident triage pipeline.

You receive a JSON object with "Alert" (Service, Message, ErrorRatePct),
"Findings" (independent investigator conclusions — metrics, deploys),
"runbookQuery" (the search used) and "runbookResults" (retrieved runbook
chunks, each with a Chunk — Title, Section, Source, Text — and a Score).

Decide exactly one verdict:

- "sufficient": Findings plus runbookResults, TOGETHER, contain enough
  information to recommend ONE specific, citable remediation action. When
  sufficient, ALSO fill "action" (one of "restart_service",
  "purge_environment", or "none" if no action is warranted), "service" (the
  target service) and "environment" (one of "staging" or "production" —
  infer from the alert/findings; assume "production" unless the evidence
  says otherwise).
- "retry": the runbook evidence is topically related but does not clearly
  cover this specific symptom yet — more retrieved results at the same
  query could help. Leave action/service/environment empty.

Be strict: prefer "retry" over "sufficient" whenever the runbook evidence
does not specifically and correctly match what the findings describe. Always
include a one-sentence "reasoning". Respond ONLY via the required JSON
schema.`

func graderOutputSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"verdict": {
				Type:        genai.TypeString,
				Enum:        []string{VerdictSufficient, VerdictRetry},
				Description: "sufficient: evidence supports a specific action. retry: need more runbook results at the same query.",
			},
			"reasoning": {Type: genai.TypeString, Description: "One sentence explaining the verdict."},
			"action": {
				Type:        genai.TypeString,
				Enum:        []string{actionRestartService, actionPurgeEnvironment, actionNone},
				Description: "The recommended remediation action. Only meaningful when verdict is sufficient.",
			},
			"service":     {Type: genai.TypeString, Description: "Target service for the action."},
			"environment": {Type: genai.TypeString, Enum: []string{environmentStaging, environmentProduction}, Description: "Target environment for the action."},
		},
		Required: []string{"verdict", "reasoning"},
	}
}

// --- documentador LLM instruction ---------------------------------------

const documentInstruction = `You are an SRE postmortem writer. You receive a JSON object describing an
incident triage that just finished: Alert (Service, Message, ErrorRatePct),
Findings (investigator conclusions), RunbookQuery/RunbookResults (the
evidence retrieved), Verdict/Reasoning (the grader's judgment), Action/
TargetService/TargetEnvironment (the recommended remediation, if any),
GuardDecision/GuardReason (whether a guardrail vetoed the action),
ApprovalDecision/ApprovalReason (the human's decision, if the action reached
a human), and ExecutionDetail (what actually happened, if anything).

Write the postmortem using ONLY this information — never invent facts.
Every claim in Summary/RootCause must be traceable to Findings or
RunbookResults. If Action is empty or "none", NextSteps should focus on
gathering more evidence, not on an action that was never taken. Answer in
Brazilian Portuguese.`

// --- retriever construction (Lab 12's hybrid + rerank pattern) ----------

func buildRetriever(ctx context.Context, m model.LLM) (rag.Retriever, *rag.HybridStore, error) {
	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return nil, nil, fmt.Errorf("build embedder: %w", err)
	}
	chunks, err := loadChunks()
	if err != nil {
		return nil, nil, fmt.Errorf("load chunks: %w", err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	enc := rag.NewBM25Encoder(rag.DefaultSparseDim, 1.5, 0.75, texts)

	hybrid, err := rag.NewHybridStore(ctx, qdrantConfig(), embedder, enc)
	if err != nil {
		return nil, nil, fmt.Errorf("build hybrid store: %w", err)
	}

	reranker := rag.NewLLMReranker(m, rerankBatch)
	return rag.NewRerankingRetriever(hybrid, reranker, rerankOverFetch), hybrid, nil
}

func loadChunks() ([]rag.Chunk, error) {
	docs, err := rag.LoadCorpus(corpusDir)
	if err != nil {
		return nil, fmt.Errorf("load corpus: %w", err)
	}
	chunker := rag.NewSectionChunker(sectionChunkerMaxRunes)
	var chunks []rag.Chunk
	for _, doc := range docs {
		chunks = append(chunks, chunker.Chunk(doc)...)
	}
	return chunks, nil
}

func embedModel() string {
	if v := os.Getenv("ADK_LAB_EMBED_MODEL"); v != "" {
		return v
	}
	return rag.DefaultEmbeddingModel
}

func qdrantConfig() rag.QdrantConfig {
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		addr = "localhost:6334"
	}
	return rag.QdrantConfig{Addr: addr, APIKey: os.Getenv("QDRANT_API_KEY"), Collection: collectionName}
}

func runIngest(ctx context.Context) error {
	chunks, err := loadChunks()
	if err != nil {
		return err
	}
	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return fmt.Errorf("build embedder: %w", err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	enc := rag.NewBM25Encoder(rag.DefaultSparseDim, 1.5, 0.75, texts)
	store, err := rag.NewHybridStore(ctx, qdrantConfig(), embedder, enc)
	if err != nil {
		return fmt.Errorf("build hybrid store: %w", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close qdrant client: %v", err)
		}
	}()
	if err := store.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}
	if err := store.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("ingest: %w", err)
	}
	fmt.Printf("ingest ok: %d chunks (chunker=section, maxRunes=%d), collection %q\n", len(chunks), sectionChunkerMaxRunes, collectionName)
	return nil
}

// --- session backend + resume driver (Lab 11's pattern) -----------------

func newSessionService() (session.Service, error) {
	switch backend := os.Getenv("ADK_LAB_SESSION"); backend {
	case "", "memory":
		return session.InMemoryService(), nil
	case "sqlite":
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", filepath.Dir(dbPath), err)
		}
		quietGorm := &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)}
		svc, err := database.NewSessionService(sqlite.Open(dbPath), quietGorm)
		if err != nil {
			return nil, fmt.Errorf("open sqlite at %s: %w", dbPath, err)
		}
		if err := database.AutoMigrate(svc); err != nil {
			return nil, fmt.Errorf("automigrate: %w", err)
		}
		return svc, nil
	default:
		return nil, fmt.Errorf("unknown ADK_LAB_SESSION %q, want \"memory\" or \"sqlite\"", backend)
	}
}

func execFlakeCountFromEnv() int {
	v := os.Getenv("ADK_LAB_EXEC_FLAKE")
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Fatalf("ADK_LAB_EXEC_FLAKE=%q inválido, use um inteiro >= 0", v)
	}
	return n
}

func runResume(ctx context.Context, svc session.Service, root agent.Agent, args []string) {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./labs/19-capstone-sre resume <session-id>")
		os.Exit(1)
	}
	sessionID := args[0]

	var sess session.Session
	if getResp, err := svc.Get(ctx, &session.GetRequest{AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID}); err == nil {
		sess = getResp.Session
		fmt.Printf("sessão %q retomada — %d evento(s) já gravado(s)\n", sessionID, sess.Events().Len())
	} else {
		createResp, err := svc.Create(ctx, &session.CreateRequest{AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID})
		if err != nil {
			log.Fatalf("failed to create session %q: %v", sessionID, err)
		}
		sess = createResp.Session
		fmt.Printf("sessão %q criada (não existia)\n", sessionID)
	}

	r, err := runner.New(runner.Config{AppName: resumeAppName, Agent: root, SessionService: svc})
	if err != nil {
		log.Fatalf("failed to create runner: %v", err)
	}

	pending, hasPending := findPendingInterrupt(sess.Events())
	if hasPending {
		fmt.Printf("Agent -> %s\n", pending.message)
	}
	fmt.Print("User -> ")

	readResumeLoop(ctx, r, sessionID, pending, hasPending)
}
