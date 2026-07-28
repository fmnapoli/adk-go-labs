package main

// Tests in this file need no network, no API key and no manually-started
// infrastructure — the one subprocess they spawn (TestMCPToolSet_Subprocess)
// is this very test binary, re-exec'd with a marker env var, exactly the
// "fork and exec" trick the go-sdk's own test suite uses
// (mcp/cmd_test.go:35-46, TestMain + runAsServer) — not network, not a
// docker/Qdrant dependency `make test` would need to provision.
//
// Two things this lab claims are proven here without ever calling a real
// model:
//
//  1. The MCP server's tool declarations actually reach the model request —
//     captured via a BeforeModelCallback exactly like Lab 16's
//     TestModeToolExposure: model.LLMRequest.Config.Tools[].FunctionDeclarations
//     is the same genai.FunctionDeclaration slice a real model would see,
//     so "does get_service_status/get_runbook/restart_service show up with
//     the schema sre_fleet_server declared" is an assertion on that slice,
//     not a live call. TestMCPDeclarations_InProcess proves it over an
//     in-memory transport (mcp.NewInMemoryTransports, no process at all);
//     TestMCPToolSet_Subprocess proves the SAME assertion holds over the
//     real mcp.CommandTransport path main.go actually uses in production —
//     a real subprocess, real stdio pipes, real JSON-RPC framing.
//  2. beforeToolGuard (main.go) vetoes restart_service(protectedService)
//     before the MCP server's own handler ever runs, and leaves every other
//     service's restart_service call to reach the real handler — proven by
//     inspecting the shape of the resulting FunctionResponse: a veto's
//     result is used AS-IS as the response (base_flow.go:1277: no
//     "output" wrapping), while mcpTool.Run's real result is wrapped in
//     {"output": ...} (tool/mcptoolset/tool.go:148-152) — the two shapes
//     cannot be confused with each other.
//
// fakeModel mirrors labs/15-guardrails/main_test.go's and
// labs/16-modos-multiagente/main_test.go's own (a package main cannot
// import another lab's package main); see either file's doc comment for why
// it exists instead of adk-go's internal/testutil.MockModel.

import (
	"context"
	"iter"
	"log"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
)

// runAsMCPServerEnv, when set in the environment, makes TestMain run this
// test binary as sre_fleet_server instead of running any test — the same
// role runAsServer plays in mcp/cmd_test.go.
const runAsMCPServerEnv = "_ADK_LAB17_TEST_RUN_AS_MCP_SERVER"

func TestMain(m *testing.M) {
	if os.Getenv(runAsMCPServerEnv) != "" {
		_ = os.Unsetenv(runAsMCPServerEnv)
		if err := runMCPServer(context.Background()); err != nil {
			log.Fatal(err)
		}
		return
	}
	os.Exit(m.Run())
}

type fakeModel struct {
	mu        sync.Mutex
	responses []*genai.Content
	calls     int
}

func (m *fakeModel) Name() string { return "fake-model" }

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

// --- 1. MCP tool declarations reach the model request -----------------------

// wantFleetTools is what sre_fleet_server (mcpserver.go) declares — checked
// against the LLMRequest both offline transports below produce.
var wantFleetTools = map[string]string{
	"get_service_status": "Returns the current status, region and error rate for one service in the fleet.",
	"get_runbook":        "Returns a short summary of the operational runbook for one known incident topic.",
	"restart_service":    "Restarts one service in the fleet. Mutating and potentially disruptive — use with care.",
}

// captureFleetDeclarations drives one turn of sre_agent over transport with
// a fakeModel that answers plain text immediately, capturing the exact
// *model.LLMRequest the ADK built — the same BeforeModelCallback technique
// Lab 16's TestModeToolExposure uses.
func captureFleetDeclarations(t *testing.T, transport mcp.Transport) *model.LLMRequest {
	t.Helper()
	fm := &fakeModel{responses: []*genai.Content{textContent("ok")}}

	var captured *model.LLMRequest
	capture := func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
		if captured == nil {
			captured = req
		}
		return nil, nil
	}

	root, err := buildAgent(fm, transport, []llmagent.BeforeModelCallback{capture}, nil)
	if err != nil {
		t.Fatalf("buildAgent: %v", err)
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
		t.Fatal("BeforeModelCallback never fired; sre_agent's request was never captured")
	}
	return captured
}

// assertFleetDeclarations checks that all three of sre_fleet_server's tools
// reached req.Config.Tools with the exact Name/Description the server
// declared, and that get_service_status's schema exposes a "service"
// property (proof the JSON Schema itself, not just the name, crossed the
// wire and survived convertTool's copy — tool/mcptoolset/tool.go:50-52).
func assertFleetDeclarations(t *testing.T, req *model.LLMRequest) {
	t.Helper()
	if req.Config == nil {
		t.Fatal("request has no Config; no function declarations were ever attached")
	}
	found := map[string]*genai.FunctionDeclaration{}
	for _, gt := range req.Config.Tools {
		for _, fd := range gt.FunctionDeclarations {
			found[fd.Name] = fd
		}
	}
	for name, wantDesc := range wantFleetTools {
		fd, ok := found[name]
		if !ok {
			t.Errorf("tool %q missing from req.Config.Tools; got %v", name, mapKeys(found))
			continue
		}
		if fd.Description != wantDesc {
			t.Errorf("tool %q description = %q, want %q (server's description must reach the model verbatim)", name, fd.Description, wantDesc)
		}
	}
	statusFD, ok := found["get_service_status"]
	if !ok {
		t.Fatal("get_service_status missing; cannot check its schema")
	}
	schema, ok := statusFD.ParametersJsonSchema.(map[string]any)
	if !ok {
		t.Fatalf("get_service_status.ParametersJsonSchema is %T, want map[string]any (the client-side shape of an MCP-sourced schema — protocol.go:1309-1310)", statusFD.ParametersJsonSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("get_service_status schema has no \"properties\" object: %#v", schema)
	}
	if _, ok := props["service"]; !ok {
		t.Errorf("get_service_status schema is missing the \"service\" property: %#v", props)
	}
}

func mapKeys(m map[string]*genai.FunctionDeclaration) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestMCPDeclarations_InProcess is the fast, zero-process version: the MCP
// server runs in the SAME process over mcp.NewInMemoryTransports (the exact
// pattern the ADK's own tool/mcptoolset/set_test.go uses for every one of
// its tests) — no subprocess, no stdio, no OS process at all.
func TestMCPDeclarations_InProcess(t *testing.T) {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	if _, err := newFleetServer().Connect(t.Context(), serverTransport, nil); err != nil {
		t.Fatalf("connect in-memory MCP server: %v", err)
	}
	assertFleetDeclarations(t, captureFleetDeclarations(t, clientTransport))
}

// TestMCPToolSet_Subprocess proves the SAME declarations survive the REAL
// transport main.go uses in production: a genuine OS subprocess talking
// newline-delimited JSON-RPC over stdin/stdout (mcp.CommandTransport,
// mcp/cmd.go:20-45), not an in-memory stand-in. The subprocess is this test
// binary itself, re-exec'd with runAsMCPServerEnv set (TestMain, above) —
// cleaned up automatically because mcp.CommandTransport's Connection.Close
// (invoked when the ClientSession this toolset opens is garbage-collected
// or the process exits) closes the child's stdin and waits for it to exit,
// escalating to SIGTERM/SIGKILL if it doesn't (mcp/cmd.go's pipeRWC.Close).
// This test does not leave a process running past its own completion: `go
// test` exiting ends the parent, whose death closes the pipe the child is
// blocked reading from, which ends the child.
func TestMCPToolSet_Subprocess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), runAsMCPServerEnv+"=1")
	transport := &mcp.CommandTransport{Command: cmd}

	assertFleetDeclarations(t, captureFleetDeclarations(t, transport))
}

// --- 2. beforeToolGuard vetoes the protected service, and only that one ----

// TestBeforeToolGuard_ProtectedServiceVetoed drives restart_service for
// protectedService and for an unprotected service, over the SAME in-process
// MCP server, and checks the FunctionResponse shape: a veto's map is used
// AS-IS (base_flow.go:1277), so protectedService's response has
// "restarted" at the TOP level; a real call's response is wrapped in
// {"output": ...} by mcpTool.Run (tool/mcptoolset/tool.go:148-152), so an
// unprotected service's response has "restarted" ONE LEVEL DEEPER, inside
// "output". The two shapes prove, without inspecting any log line, that the
// vetoed call never reached mcpTool.Run at all.
func TestBeforeToolGuard_ProtectedServiceVetoed(t *testing.T) {
	tests := []struct {
		name          string
		service       string
		wantTopLevel  bool // true: vetoed (guard's own map); false: real call (wrapped in "output")
		wantRestarted bool
	}{
		{name: "protected service is vetoed before reaching the MCP server", service: protectedService, wantTopLevel: true, wantRestarted: false},
		{name: "unprotected service reaches the real MCP handler", service: "checkout-api", wantTopLevel: false, wantRestarted: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clientTransport, serverTransport := mcp.NewInMemoryTransports()
			if _, err := newFleetServer().Connect(t.Context(), serverTransport, nil); err != nil {
				t.Fatalf("connect in-memory MCP server: %v", err)
			}

			fm := &fakeModel{responses: []*genai.Content{
				functionCallContent("call-1", "restart_service", map[string]any{"service": tc.service}),
				textContent("ok"),
			}}
			root, err := buildAgent(fm, clientTransport, nil, []llmagent.BeforeToolCallback{beforeToolGuard})
			if err != nil {
				t.Fatalf("buildAgent: %v", err)
			}
			r, err := runner.NewInMemory("test_app", root)
			if err != nil {
				t.Fatalf("runner.NewInMemory: %v", err)
			}

			var response map[string]any
			msg := genai.NewContentFromText("restart "+tc.service, genai.RoleUser)
			for ev, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
				if err != nil {
					t.Fatalf("run: %v", err)
				}
				if ev.Content == nil {
					continue
				}
				for _, p := range ev.Content.Parts {
					if p.FunctionResponse != nil && p.FunctionResponse.Name == "restart_service" {
						response = p.FunctionResponse.Response
					}
				}
			}
			if response == nil {
				t.Fatal("no restart_service FunctionResponse observed")
			}

			if tc.wantTopLevel {
				restarted, ok := response["restarted"].(bool)
				if !ok {
					t.Fatalf("response[\"restarted\"] missing or not a bool (want a top-level veto result): %#v", response)
				}
				if restarted != tc.wantRestarted {
					t.Errorf("restarted = %v, want %v", restarted, tc.wantRestarted)
				}
				if _, wrapped := response["output"]; wrapped {
					t.Error("response has an \"output\" key; a vetoed call should never reach mcpTool.Run's wrapping")
				}
			} else {
				output, ok := response["output"].(map[string]any)
				if !ok {
					t.Fatalf("response[\"output\"] missing or not a map (want mcpTool.Run's wrapping): %#v", response)
				}
				restarted, ok := output["restarted"].(bool)
				if !ok {
					t.Fatalf("response[\"output\"][\"restarted\"] missing or not a bool: %#v", output)
				}
				if restarted != tc.wantRestarted {
					t.Errorf("restarted = %v, want %v", restarted, tc.wantRestarted)
				}
			}
		})
	}
}
