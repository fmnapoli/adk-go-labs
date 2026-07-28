// Exercício 4 (quebrado de propósito) — labs/17-mcp/README.md.
//
// The SAME agent shape as ../../main.go (sre_agent, no beforeToolGuard —
// there is nothing to guard here, the point is the SERVER, not the
// callback), pointed at newBrokenServer (mcpserver.go) instead of
// ../../mcpserver.go's well-behaved newFleetServer. Mode is picked by
// ADK_LAB17_BROKEN_MODE ("badschema", the default, or "crash").
//
// What actually happens, run live, with each mode:
//
//   - "badschema": mcptoolset.New succeeds. Connecting succeeds. Listing
//     tools succeeds — nothing on the client side ever calls Resolve() on
//     what the server sent (that validation is generic mcp.AddTool's job,
//     entirely on the SERVER side, and this server bypasses it on purpose —
//     see mcpserver.go). convertTool (tool/mcptoolset/tool.go:50-52) copies
//     the broken schema into the FunctionDeclaration UNCHANGED. The request
//     reaches the model with a syntactically-nonsensical "type" on the
//     "service" property — proved offline, no LLM, by
//     TestBadSchemaReachesModelRequestUnvalidated (main_test.go). Whether
//     that succeeds or fails depends entirely on what the REAL Gemini API
//     does with it when this program is actually run — see the parent
//     README's Exercícios item 4 for the transcript.
//
//   - "crash": the first get_service_status call succeeds normally (that
//     tool's handler is fine in this mode). Asking to restart a service
//     calls restart_service, whose handler is crashOnRestart — an
//     unrecovered panic that kills the process, no response ever written.
//     See the parent README for what the agent does with that: whether
//     mcptoolset's built-in reconnect (tool/mcptoolset/client.go's
//     connectionRefresher) masks it or not.
//
//	ADK_LAB17_BROKEN_MODE=badschema go run ./labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server console
//	ADK_LAB17_BROKEN_MODE=crash     go run ./labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server console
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
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

func brokenMode() string {
	if m := os.Getenv("ADK_LAB17_BROKEN_MODE"); m != "" {
		return m
	}
	return "badschema"
}

// selfTransport mirrors ../../main.go's — re-execs this same binary with
// "mcpserver" plus the chosen mode.
func selfTransport(mode string) (mcp.Transport, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve own executable to spawn as MCP server: %w", err)
	}
	return &mcp.CommandTransport{Command: exec.Command(exe, "mcpserver", mode)}, nil
}

func main() {
	ctx := context.Background()
	mode := brokenMode()

	if len(os.Args) > 1 && os.Args[1] == "mcpserver" {
		serverMode := mode
		if len(os.Args) > 2 {
			serverMode = os.Args[2]
		}
		if err := runMCPServer(ctx, serverMode); err != nil {
			log.Fatalf("mcp server (mode=%s): %v", serverMode, err)
		}
		return
	}

	m := labkit.MustModel(ctx)
	transport, err := selfTransport(mode)
	if err != nil {
		log.Fatalf("mcp transport: %v", err)
	}

	ts, err := mcptoolset.New(mcptoolset.Config{Transport: transport})
	if err != nil {
		log.Fatalf("build MCP toolset: %v", err)
	}

	root, err := llmagent.New(llmagent.Config{
		Name:  "sre_agent_broken",
		Model: m,
		Description: fmt.Sprintf("SRE agent connected to a DELIBERATELY MISBEHAVING MCP server "+
			"(mode=%s) — Lab 17 Exercício 4.", mode),
		Instruction: "You are an on-call SRE. Use get_service_status to check services, and " +
			"restart_service when asked to restart something. Answer in Brazilian Portuguese, briefly.",
		Toolsets: []tool.Toolset{ts},
	})
	if err != nil {
		log.Fatalf("build sre_agent_broken: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
