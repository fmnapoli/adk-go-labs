package main

import (
	"context"
	"iter"
	"strings"
	"sync"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
)

// fakeModel is this lab's own stand-in for a real model.LLM (the interface
// is just Name()+GenerateContent — model/llm.go:26-29). It replays a fixed
// queue of *genai.Content responses, one per call, so a full tool-calling
// turn (function call, then final text after the tool result comes back)
// is reproducible offline, with no network and no API key. Same shape as
// adk-go's own internal/testutil.MockModel (test_agent_runner.go:145-177),
// which this module cannot import — internal packages are only importable
// from within google.golang.org/adk/v2's own module tree.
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

// functionCallContent builds the *genai.Content a real model would produce
// when it decides to call a tool.
func functionCallContent(id, name string, args map[string]any) *genai.Content {
	return &genai.Content{
		Role: string(genai.RoleModel),
		Parts: []*genai.Part{{
			FunctionCall: &genai.FunctionCall{ID: id, Name: name, Args: args},
		}},
	}
}

// runOpsTurn runs a single user turn against a freshly-built "ops" agent
// (llmagent.Config's eight callbacks attached, per buildOpsAgent(m, true))
// backed by fakeModel, and returns every event the run yielded plus the
// fakeModel used, so the test can inspect both the transcript and how many
// times the (fake) model was actually called.
func runOpsTurn(t *testing.T, responses []*genai.Content, userText string) (*fakeModel, []*session.Event) {
	t.Helper()
	resetCBTrace()

	fm := &fakeModel{responses: responses}
	opsAgent, err := buildOpsAgent(fm, true)
	if err != nil {
		t.Fatalf("buildOpsAgent: %v", err)
	}

	r, err := runner.NewInMemory("test_app", opsAgent)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	var events []*session.Event
	msg := genai.NewContentFromText(userText, genai.RoleUser)
	for ev, runErr := range r.Run(t.Context(), "test_user", "test_session", msg, agent.RunConfig{}) {
		if runErr != nil {
			t.Fatalf("run: %v", runErr)
		}
		events = append(events, ev)
	}
	return fm, events
}

// TestCallbackOrdering is this lab's central deterministic proof: for one
// turn that calls a (benign, non-vetoed) tool, the eight llmagent callbacks
// fire in exactly this order — BeforeAgent once, then a BeforeModel/
// AfterModel pair for the round that produces the function call, then
// BeforeTool/AfterTool around the tool itself, then a SECOND BeforeModel/
// AfterModel pair for the round that turns the tool result into the final
// answer, then AfterAgent once. OnModelError/OnToolError never fire here —
// nothing failed — see TestBeforeToolGuard_ProductionVetoedStagingAsksConfirmation
// for a run where OnToolError does fire.
func TestCallbackOrdering(t *testing.T) {
	responses := []*genai.Content{
		functionCallContent("call-1", "get_service_status", map[string]any{"service": "checkout-api"}),
		genai.NewContentFromText("checkout-api está degraded na região sa-east-1.", genai.RoleModel),
	}

	fm, events := runOpsTurn(t, responses, "qual o status do checkout-api?")

	if len(events) == 0 {
		t.Fatal("expected at least one event, got none")
	}
	if got := fm.callCount(); got != 2 {
		t.Fatalf("fakeModel was called %d times, want 2 (function-call round + summarize round)", got)
	}

	want := []string{
		"BeforeAgent/ops",
		"BeforeModel/ops",
		"AfterModel/ops",
		"BeforeTool/ops",
		"AfterTool/ops",
		"BeforeModel/ops",
		"AfterModel/ops",
		"AfterAgent/ops",
	}
	got := snapshotCBTrace()
	if len(got) != len(want) {
		t.Fatalf("callback trace = %v (len %d), want %v (len %d)", got, len(got), want, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("callback[%d] = %q, want %q\nfull trace: %v", i, got[i], want[i], got)
		}
	}
}

// TestBeforeModelGuard_BlocksPIIWithoutCallingModel is guardrail #1, proven
// offline: a user message containing a CPF never reaches fakeModel at all
// (callCount stays 0) — beforeModelGuard's non-nil *model.LLMResponse short-
// circuits the call (llmagent.go:362-366), and the synthetic refusal text
// is what the run yields back instead.
func TestBeforeModelGuard_BlocksPIIWithoutCallingModel(t *testing.T) {
	responses := []*genai.Content{
		genai.NewContentFromText("this text must never be reached", genai.RoleModel),
	}

	fm, events := runOpsTurn(t, responses, "meu CPF é 111.444.777-35, qual o status do checkout-api?")

	if got := fm.callCount(); got != 0 {
		t.Fatalf("fakeModel was called %d times, want 0 — PII must be blocked before the model", got)
	}

	found := false
	for _, ev := range events {
		if ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if strings.Contains(p.Text, "BLOCKED_BY_GUARDRAIL") {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no event carried the BLOCKED_BY_GUARDRAIL refusal text; events: %+v", events)
	}

	trace := snapshotCBTrace()
	if len(trace) == 0 || trace[0] != "BeforeAgent/ops" || trace[1] != "BeforeModel/ops" {
		t.Errorf("callback trace = %v, want it to start with [BeforeAgent/ops BeforeModel/ops]", trace)
	}
	for _, name := range trace {
		if name == "AfterModel/ops" {
			t.Errorf("AfterModel/ops fired, but the model was never called: trace=%v", trace)
		}
	}
}

// TestBeforeToolGuard_ProductionVetoedStagingAsksConfirmation is guardrail
// #2, proven offline, contrasting the two environments in one test:
//
//   - environment=production: beforeToolGuard vetoes before tool.Run is
//     ever reached (llmagent.go:380-390) — no confirmation is requested, so
//     OnToolError never fires, because nothing failed inside the tool: the
//     tool never ran.
//   - environment=staging: beforeToolGuard allows the call through, and
//     purge_environment's own RequireConfirmation:true (functiontool.Config)
//     makes tool.Run ask for confirmation on this, its first, invocation
//     (functiontool/function.go:202-224) — which surfaces as an error
//     (tool.ErrConfirmationRequired), so OnToolError DOES fire, even though
//     nothing is "broken": this is the confirmation handshake starting, not
//     a failure.
func TestBeforeToolGuard_ProductionVetoedStagingAsksConfirmation(t *testing.T) {
	responses := func(env string) []*genai.Content {
		return []*genai.Content{
			functionCallContent("call-1", "purge_environment", map[string]any{"environment": env}),
			genai.NewContentFromText("ok, relatei o resultado ao operador.", genai.RoleModel),
		}
	}

	t.Run("production is vetoed before confirmation is ever requested", func(t *testing.T) {
		_, _ = runOpsTurn(t, responses("production"), "purge the production environment")
		trace := snapshotCBTrace()

		vetoed := false
		for _, name := range trace {
			if name == "OnToolError/ops" {
				t.Errorf("OnToolError fired for the vetoed production call; trace=%v", trace)
			}
			if name == "BeforeTool/ops" {
				vetoed = true
			}
		}
		if !vetoed {
			t.Errorf("BeforeTool/ops never fired; trace=%v", trace)
		}
	})

	t.Run("staging passes the veto and reaches the confirmation handshake", func(t *testing.T) {
		_, _ = runOpsTurn(t, responses("staging"), "purge the staging environment")
		trace := snapshotCBTrace()

		sawOnToolError := false
		for _, name := range trace {
			if name == "OnToolError/ops" {
				sawOnToolError = true
			}
		}
		if !sawOnToolError {
			t.Errorf("expected OnToolError/ops (confirmation handshake starting) for staging; trace=%v", trace)
		}
	})
}
