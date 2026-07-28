package main

// TestBadSchemaReachesModelRequestUnvalidated is the offline half of
// Exercício 4's "badschema" mode: no LLM, no subprocess, just
// mcp.NewInMemoryTransports() connected to newBrokenServer("badschema")
// (mcpserver.go) and a BeforeModelCallback capturing the exact
// *model.LLMRequest the ADK built — same technique as ../../main_test.go's
// TestMCPDeclarations_InProcess. It proves the claim in main.go's package
// doc comment mechanically: the broken "type" survives connect, survives
// ListTools, survives convertTool, and lands in req.Config.Tools completely
// unchanged. What a REAL model does with it is a separate question this
// test cannot answer — see the parent lab's README, Exercícios item 4, for
// the live transcript.

import (
	"context"
	"iter"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
)

// fakeModel mirrors ../../main_test.go's own — package main cannot import
// package main.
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

func TestBadSchemaReachesModelRequestUnvalidated(t *testing.T) {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	if _, err := newBrokenServer("badschema").Connect(t.Context(), serverTransport, nil); err != nil {
		t.Fatalf("connect in-memory broken MCP server: %v", err)
	}

	ts, err := mcptoolset.New(mcptoolset.Config{Transport: clientTransport})
	if err != nil {
		t.Fatalf("mcptoolset.New: %v", err)
	}

	fm := &fakeModel{responses: []*genai.Content{genai.NewContentFromText("ok", genai.RoleModel)}}
	var captured *model.LLMRequest
	capture := func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
		if captured == nil {
			captured = req
		}
		return nil, nil
	}

	root, err := llmagent.New(llmagent.Config{
		Name:                 "sre_agent_broken_test",
		Model:                fm,
		Toolsets:             []tool.Toolset{ts},
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{capture},
	})
	if err != nil {
		t.Fatalf("build agent: %v", err)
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
		t.Fatal("BeforeModelCallback never fired")
	}

	var fd *genai.FunctionDeclaration
	for _, gt := range captured.Config.Tools {
		for _, cand := range gt.FunctionDeclarations {
			if cand.Name == "get_service_status" {
				fd = cand
			}
		}
	}
	if fd == nil {
		t.Fatal("get_service_status missing from req.Config.Tools")
	}

	schema, ok := fd.ParametersJsonSchema.(map[string]any)
	if !ok {
		t.Fatalf("ParametersJsonSchema is %T, want map[string]any", fd.ParametersJsonSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema has no properties object: %#v", schema)
	}
	service, ok := props["service"].(map[string]any)
	if !ok {
		t.Fatalf("schema has no \"service\" property: %#v", props)
	}
	const wantBrokenType = "this-is-not-a-real-json-schema-type"
	if got := service["type"]; got != wantBrokenType {
		t.Errorf("service.type = %v, want the deliberately-broken %q to have survived unvalidated all the way into the model request", got, wantBrokenType)
	}
}
