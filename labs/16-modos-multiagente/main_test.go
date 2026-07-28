package main

// Tests in this file need no network and no API key. They prove the two
// things this lab claims about Mode without ever calling a real model:
//
//  1. Which tools ops_coordinator's own LLMRequest ends up with — captured
//     via a BeforeModelCallback, model.LLMRequest.Tools (model/llm.go:37)
//     is a public map[string]any keyed by tool name, so "is on_call_advisor
//     reachable only via transfer_to_agent, and ticket_filer/report_formatter
//     only as plain tools" is a map-key assertion, not a guess. There is no
//     public accessor that lists an agent's installed tools directly — Agent
//     (agent/agent.go:41-49) exposes Name/Description/SubAgents/Run, nothing
//     tool-shaped — so the request is the only outside-the-package window
//     onto what installTaskTools (llmagent.go:135-179) actually built.
//  2. What actually happens, mechanically, when a coordinator's model
//     attempts transfer_to_agent against a ModeSingleTurn sub-agent — the
//     broken exercise's failure mode, reproduced deterministically with a
//     fakeModel that emits exactly that (illegal, out-of-enum) function
//     call, instead of hoping a real model attempts it during a live run.
//
// fakeModel mirrors labs/15-guardrails/main_test.go's own (a package main
// cannot import another lab's package main); see that file's doc comment
// for why it exists instead of adk-go's internal/testutil.MockModel.

import (
	"context"
	"iter"
	"strings"
	"sync"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/agenttool"
)

type fakeModel struct {
	mu        sync.Mutex
	responses []*genai.Content
	calls     int
}

func (m *fakeModel) Name() string { return "fake-model" }

func (m *fakeModel) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func (m *fakeModel) GenerateContent(_ context.Context, _ *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		m.mu.Lock()
		var content *genai.Content
		if m.calls < len(m.responses) {
			content = m.responses[m.calls]
		} else {
			content = genai.NewContentFromText("(fakeModel: no more canned responses)", genai.RoleModel)
		}
		m.calls++
		m.mu.Unlock()
		yield(&model.LLMResponse{Content: content}, nil)
	}
}

var _ model.LLM = (*fakeModel)(nil)

func textContent(text string) *genai.Content {
	return genai.NewContentFromText(text, genai.RoleModel)
}

func functionCallContent(id, name string, args map[string]any) *genai.Content {
	return &genai.Content{
		Role: string(genai.RoleModel),
		Parts: []*genai.Part{{
			FunctionCall: &genai.FunctionCall{ID: id, Name: name, Args: args},
		}},
	}
}

// --- 1. Tool exposure per Mode, no LLM ------------------------------------

// TestModeToolExposure drives exactly one turn of ops_coordinator with a
// fakeModel that answers with plain text (ending the turn immediately) and
// inspects the captured request. This is the deterministic version of the
// table in main.go's package doc: three sub-agents, three different
// installation mechanisms, one request.
func TestModeToolExposure(t *testing.T) {
	fm := &fakeModel{responses: []*genai.Content{textContent("ok")}}

	var captured *model.LLMRequest
	capture := func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
		if captured == nil { // only the first call is ops_coordinator's own
			captured = req
		}
		return nil, nil
	}

	root, err := buildCoordinator(fm, capture)
	if err != nil {
		t.Fatalf("buildCoordinator: %v", err)
	}
	r, err := runner.NewInMemory("test_app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := genai.NewContentFromText("oi", genai.RoleUser)
	for _, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	}

	if captured == nil {
		t.Fatal("BeforeModelCallback never fired; ops_coordinator's request was never captured")
	}

	// ModeChat's on_call_advisor is reached ONLY via transfer_to_agent — it
	// must NOT appear as its own named tool.
	if _, ok := captured.Tools["on_call_advisor"]; ok {
		t.Error("on_call_advisor appears as a plain tool; it should only be reachable via transfer_to_agent")
	}
	// ModeTask's ticket_filer and ModeSingleTurn's report_formatter are
	// reached ONLY as plain tools (NewTaskAgentTool / NewSingleTurnTool),
	// auto-installed by installTaskTools (llmagent.go:135-179).
	for _, name := range []string{"ticket_filer", "report_formatter"} {
		if _, ok := captured.Tools[name]; !ok {
			t.Errorf("%s is missing from Tools; ModeTask/ModeSingleTurn sub-agents must be installed as plain tools", name)
		}
	}
	transferTool, ok := captured.Tools["transfer_to_agent"].(tool.Tool)
	if !ok {
		t.Fatal("transfer_to_agent tool is missing from the request entirely")
	}

	enum := transferToAgentEnum(t, captured, transferTool.Name())
	if !slicesContains(enum, "on_call_advisor") {
		t.Errorf("transfer_to_agent's agent_name enum %v does not include on_call_advisor", enum)
	}
	for _, name := range []string{"ticket_filer", "report_formatter"} {
		if slicesContains(enum, name) {
			t.Errorf("transfer_to_agent's agent_name enum %v includes %s — ModeTask/ModeSingleTurn sub-agents must be excluded (agent_transfer.go:226-236, isUntransferableMode)", enum, name)
		}
	}
}

// transferToAgentEnum digs the declared "agent_name" enum values out of
// req.Config.Tools — the same genai.FunctionDeclaration a real model would
// receive, so this reads exactly what the model is told it may call
// transfer_to_agent with.
func transferToAgentEnum(t *testing.T, req *model.LLMRequest, toolName string) []string {
	t.Helper()
	if req.Config == nil {
		t.Fatal("request has no Config; no function declarations were ever attached")
	}
	for _, gt := range req.Config.Tools {
		for _, fd := range gt.FunctionDeclarations {
			if fd.Name != toolName {
				continue
			}
			agentName, ok := fd.Parameters.Properties["agent_name"]
			if !ok {
				t.Fatalf("%s's declaration has no agent_name parameter", toolName)
			}
			return agentName.Enum
		}
	}
	t.Fatalf("%s's function declaration was not found in req.Config.Tools", toolName)
	return nil
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// --- 2. Delegation actually transfers control, mechanically ---------------

// TestDelegation_TransferMovesControlToSubAgent scripts a fakeModel that,
// as ops_coordinator, immediately calls transfer_to_agent("on_call_advisor"),
// then (now running AS on_call_advisor, same fakeModel instance, next
// canned response) answers with plain text. The run must produce an event
// authored by on_call_advisor with real content — proving the transfer
// actually dispatched execution to the sub-agent within the SAME turn, not
// just that a function call happened.
func TestDelegation_TransferMovesControlToSubAgent(t *testing.T) {
	fm := &fakeModel{responses: []*genai.Content{
		functionCallContent("call-1", "transfer_to_agent", map[string]any{"agent_name": "on_call_advisor"}),
		textContent("checkout-api está degraded."),
	}}
	root, err := buildCoordinator(fm)
	if err != nil {
		t.Fatalf("buildCoordinator: %v", err)
	}
	r, err := runner.NewInMemory("test_app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	var sawTransfer bool
	var lastAuthor string
	msg := genai.NewContentFromText("checkout-api está com erro alto", genai.RoleUser)
	for ev, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if ev.Actions.TransferToAgent == "on_call_advisor" {
			sawTransfer = true
		}
		if ev.Content != nil {
			lastAuthor = ev.Author
		}
	}

	if !sawTransfer {
		t.Fatal("no event carried Actions.TransferToAgent=\"on_call_advisor\"; transfer never happened")
	}
	if lastAuthor != "on_call_advisor" {
		t.Errorf("last content-bearing event authored by %q, want \"on_call_advisor\" — control should have moved to the sub-agent", lastAuthor)
	}
	if got := fm.callCount(); got != 2 {
		t.Errorf("fakeModel called %d times, want 2 (coordinator's transfer decision + on_call_advisor's own answer)", got)
	}
}

// --- 3. Invocation (agenttool) always returns control ----------------------

// TestInvocation_AgentToolReturnsControlToCaller wraps a fresh
// on_call_advisor in agenttool.New instead of listing it as a SubAgent.
// The fakeModel script has the caller call the tool, the wrapped agent
// answer, and the caller produce a final summary — three model calls, all
// authored by root_invoke on the final event: control never left it.
func TestInvocation_AgentToolReturnsControlToCaller(t *testing.T) {
	fm := &fakeModel{responses: []*genai.Content{
		functionCallContent("call-1", "on_call_advisor", map[string]any{"request": "checkout-api está com erro alto"}),
		textContent("checkout-api está degraded."),
		textContent("O advisor confirmou: checkout-api está degraded."),
	}}
	advisor, err := buildOnCallAdvisor(fm, "on_call_advisor")
	if err != nil {
		t.Fatalf("buildOnCallAdvisor: %v", err)
	}
	root, err := llmagent.New(llmagent.Config{
		Name:        "root_invoke",
		Model:       fm,
		Tools:       []tool.Tool{agenttool.New(advisor, nil)},
		Instruction: "Call the on_call_advisor tool with the user's request, then relay its answer.",
	})
	if err != nil {
		t.Fatalf("build root_invoke: %v", err)
	}
	r, err := runner.NewInMemory("test_app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	var lastAuthor string
	msg := genai.NewContentFromText("checkout-api está com erro alto", genai.RoleUser)
	for ev, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if ev.Content != nil {
			lastAuthor = ev.Author
		}
	}

	if lastAuthor != "root_invoke" {
		t.Errorf("last content-bearing event authored by %q, want \"root_invoke\" — agenttool must return control to the caller", lastAuthor)
	}
	if got := fm.callCount(); got != 3 {
		t.Errorf("fakeModel called %d times, want 3 (root's tool-call decision + on_call_advisor's own turn + root's summary)", got)
	}
}

// --- 4. The broken exercise, mechanically, with no LLM ---------------------

// TestBrokenExercise_TransferToModeSingleTurnFails is the offline proof of
// what Exercício 4 shows live: even if a model DOES emit
// transfer_to_agent(agent_name="report_formatter") — which this test forces
// by canning exactly that function call, sidestepping the question of
// whether a real model would ever choose to — the run fails. agentToRun
// (base_flow.go:944-956) recomputes transferTargets, which excludes
// ModeSingleTurn/ModeTask agents (isUntransferableMode, agent_transfer.go:
// 226-236) the same way it did when building the enum; report_formatter is
// not in that list regardless of what the model asked for, so
// base_flow.go:667-669 yields a hard error instead of a model-visible tool
// result.
func TestBrokenExercise_TransferToModeSingleTurnFails(t *testing.T) {
	fm := &fakeModel{responses: []*genai.Content{
		functionCallContent("call-1", "transfer_to_agent", map[string]any{"agent_name": "report_formatter"}),
	}}
	advisor, err := buildOnCallAdvisor(fm, "on_call_advisor")
	if err != nil {
		t.Fatalf("buildOnCallAdvisor: %v", err)
	}
	formatter, err := buildReportFormatter(fm)
	if err != nil {
		t.Fatalf("buildReportFormatter: %v", err)
	}
	root, err := llmagent.New(llmagent.Config{
		Name:      "root_broken",
		Model:     fm,
		SubAgents: []agent.Agent{advisor, formatter},
		Instruction: "When asked for a report, transfer to report_formatter " +
			"(WRONG on purpose — see Exercício 4).",
	})
	if err != nil {
		t.Fatalf("build root_broken: %v", err)
	}
	r, err := runner.NewInMemory("test_app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	var gotErr error
	msg := genai.NewContentFromText("gera o relatório", genai.RoleUser)
	for _, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
		if err != nil {
			gotErr = err
			break
		}
	}

	if gotErr == nil {
		t.Fatal("expected a run error; the model's transfer_to_agent call named a ModeSingleTurn agent, which should be unreachable")
	}
	if !strings.Contains(gotErr.Error(), "failed to find agent") || !strings.Contains(gotErr.Error(), "report_formatter") {
		t.Errorf("run error = %q, want it to mention \"failed to find agent\" and \"report_formatter\"", gotErr.Error())
	}
}
