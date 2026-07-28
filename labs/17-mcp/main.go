// Lab 17 — MCP.
//
// `mcptoolset.New(cfg)` (tool/mcptoolset/set.go:51) connects an ADK agent to
// an MCP (Model Context Protocol) server and returns a `tool.Toolset` — not
// a `tool.Tool` you wrote. That distinction is the whole lab: for every
// prior lab's tools (Lab 01 onward), the schema, description, latency and
// failure mode are all things THIS repo controls, because THIS repo wrote
// the handler. From here on, none of that is true. `sre_fleet_server`
// (mcpserver.go) is a real MCP server this lab happens to also write, but
// the agent talks to it exactly the way it would talk to anyone else's —
// over a wire (stdio, here — mcp.CommandTransport), trusting whatever
// tool/schema/description comes back.
//
// Two processes, one binary. `go run ./labs/17-mcp mcpserver` runs ONLY
// runMCPServer (mcpserver.go) over stdio and nothing else; `go run
// ./labs/17-mcp console` (the default) builds the agent, which re-execs
// ITSELF with the "mcpserver" argument as a subprocess (selfTransport,
// below) and talks MCP to it — a real OS process, not a goroutine or an
// in-memory shortcut. That is the first cost the README's Teoria section
// names: MCP buys reuse across agents/languages at the price of "another
// process to run and version."
//
// mcptoolset's own conversion (convertTool, tool/mcptoolset/tool.go:32-57)
// copies whatever InputSchema the server sent, UNVALIDATED, into the
// genai.FunctionDeclaration the model receives (tool.go:50-52: "since
// t.InputSchema ... is a pointer ... and the destination ... is an
// interface"). Nothing in the ADK checks that schema is sane, and nothing in
// the ADK checks that the tool's Description is accurate — both become part
// of the model's prompt verbatim, sight unseen. beforeToolGuard (below) is
// this lab's answer to that: the same BeforeToolCallback technique Lab 15
// used to veto purge_environment (llmagent.go:390: returning a non-nil
// result skips tool.Run) applied to a tool this repo did not write and
// cannot audit from the agent side — restart_service's actual
// implementation lives in mcpserver.go, reachable only through its name,
// description and schema, exactly the trust boundary this lab is about.
//
//	go run ./labs/17-mcp console                              # agent + real MCP subprocess, interactive
//	go run ./labs/17-mcp mcpserver                             # (internal) runs only the MCP server, for CommandTransport to spawn
//
// The deliberately-broken exercise (Exercícios, item 4) is a separate
// program in solucao/exercicio-4-quebrado-mcp-server: an MCP server that
// registers a tool with a syntactically-nonsensical property schema (via
// the LOWER-level mcp.Server.AddTool, which — unlike the mcp.AddTool used
// here — does not validate it), and a second mode where a tool crashes the
// whole process mid-call. See that directory's package doc comment for
// exactly where each failure surfaces.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// protectedService is the one service restart_service refuses to touch,
// unconditionally, no matter how the request is phrased or what the model
// decides — see beforeToolGuard and Exercícios item 3 (swap this constant
// and confirm the veto follows the VALUE, not a hardcoded name).
const protectedService = "auth-gateway"

// selfTransport spawns THIS SAME BINARY with the "mcpserver" argument as a
// subprocess and talks MCP to it over stdin/stdout via
// mcp.CommandTransport (tool/mcptoolset/set.go:101-102: Config.Transport is
// an mcp.Transport, embedded verbatim, no ADK-specific wrapping). This is
// the self-exec ("fork and exec") trick the go-sdk's own test suite uses
// for exactly this purpose (mcp/cmd_test.go:239-250,
// createServerCommand) — spawn the current executable again with a marker
// telling it to behave as the server instead of the client.
func selfTransport() (mcp.Transport, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve own executable to spawn as MCP server: %w", err)
	}
	return &mcp.CommandTransport{Command: exec.Command(exe, "mcpserver")}, nil
}

// beforeToolGuard vetoes restart_service(service=protectedService)
// unconditionally, in Go, before mcpTool.Run (tool/mcptoolset/tool.go:94)
// ever reaches out to the MCP server. llmagent.go:390's BeforeToolCallback
// doc comment: a non-nil result skips the real tool call — the exact
// mechanism Lab 15's beforeToolGuard used for purge_environment
// (base_flow.go:1233-1246 confirms the code: if this returns non-nil,
// `tool.Run` never executes). Applied here to an MCP-sourced tool instead of
// a functiontool, the point sharpens: this repo did not write
// restartService's handler (mcpserver.go) and cannot review it from here —
// only its Name(), Description() and Declaration() are visible on this side
// of the wire. Guarding by NAME and ARGUMENT VALUE in Go is enforceable
// regardless of what the handler on the other end actually does; trusting a
// prompt instruction like "never restart auth-gateway" would not be,
// exactly as Lab 15 established for purge_environment.
func beforeToolGuard(_ agent.Context, t tool.Tool, args map[string]any) (map[string]any, error) {
	if t.Name() != "restart_service" {
		return nil, nil
	}
	service, _ := args["service"].(string)
	if service != protectedService {
		return nil, nil
	}
	return map[string]any{
		"service":   service,
		"restarted": false,
		"message":   fmt.Sprintf("blocked by code guardrail: %s is protected and cannot be restarted through this agent", protectedService),
	}, nil
}

// buildAgent wires mcptoolset.New's returned tool.Toolset into
// llmagent.Config.Toolsets (llmagent.go:325) — a separate slice from Tools
// (established by earlier labs: Toolsets are resolved lazily, per request,
// against whatever the server currently offers). beforeModel/beforeTool are
// both optional (main_test.go passes one or the other, never both in the
// same test) so tests can capture the request or exercise the guardrail
// independently, and main() itself only needs beforeTool.
func buildAgent(m model.LLM, transport mcp.Transport, beforeModel []llmagent.BeforeModelCallback, beforeTool []llmagent.BeforeToolCallback) (agent.Agent, error) {
	ts, err := mcptoolset.New(mcptoolset.Config{Transport: transport})
	if err != nil {
		return nil, fmt.Errorf("build MCP toolset: %w", err)
	}
	return llmagent.New(llmagent.Config{
		Name: "sre_agent",
		Model: m,
		Description: "SRE agent whose fleet-status, runbook and restart tools are served by an external MCP " +
			"server, not by this agent's own code.",
		Instruction: "You are an on-call SRE. Use get_service_status to check services, get_runbook for known " +
			"incident topics (checkout-latency, kafka-consumer-lag, postgres-connection-pool, " +
			"certificate-rotation), and restart_service when asked to restart something — call it directly, " +
			"do not ask for confirmation in prose first. Answer in Brazilian Portuguese, briefly.",
		Toolsets:             []tool.Toolset{ts},
		BeforeModelCallbacks: beforeModel,
		BeforeToolCallbacks:  beforeTool,
	})
}

func main() {
	ctx := context.Background()

	// Dispatch to the server role BEFORE anything else — including loading
	// .env or building a model, neither of which the server side needs.
	if len(os.Args) > 1 && os.Args[1] == "mcpserver" {
		if err := runMCPServer(ctx); err != nil {
			log.Fatalf("mcp server: %v", err)
		}
		return
	}

	m := labkit.MustModel(ctx)
	transport, err := selfTransport()
	if err != nil {
		log.Fatalf("mcp transport: %v", err)
	}
	root, err := buildAgent(m, transport, nil, []llmagent.BeforeToolCallback{beforeToolGuard})
	if err != nil {
		log.Fatalf("build sre_agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
