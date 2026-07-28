// mcpserver.go — Exercício 4 (quebrado de propósito), labs/17-mcp/README.md.
//
// A misbehaving MCP server, in two modes selected by the second CLI
// argument (default "badschema"):
//
//   - "badschema": registers get_service_status through the LOW-LEVEL
//     mcp.Server.AddTool (mcp/server.go:238), not the generic mcp.AddTool
//     ../../mcpserver.go's newFleetServer uses. The generic AddTool
//     validates a tool's schema by calling Resolve() before the server ever
//     accepts a call (toolForErr, mcp/server.go:285, Resolve() at :439/:466)
//     and PANICS if that fails (AddTool, mcp/server.go:500-503) — a
//     well-behaved server cannot ship a schema Resolve() rejects. The
//     low-level Server.AddTool only checks that the TOP-LEVEL schema has
//     `"type": "object"` (mcp/server.go:238-261) — it never looks inside
//     "properties". That gap is exactly where this exercise lives: a
//     server can publish `{"type":"object","properties":{"service":
//     {"type":"this-is-not-a-json-schema-type"}}}` and pass registration.
//
//   - "crash": registers get_service_status normally (works fine) plus
//     restart_service, whose handler panics unconditionally, killing the
//     whole process (unrecovered — the go-sdk does not recover() around
//     tool handlers) — the process dies mid-call, before writing any
//     response.
//
// Neither failure is caught anywhere between the server and the model: see
// the parent lab's README (Exercícios, item 4) for exactly where each one
// surfaces instead — verified by running this program for real, not
// guessed from reading the code.
package main

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ServiceStatusArgs/Result and serviceFleet duplicate
// ../../mcpserver.go's — package main cannot import package main, same
// convention every lab in this repo follows.
type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker, search-indexer, auth-gateway"`
}

type ServiceStatusResult struct {
	Service      string  `json:"service"`
	Status       string  `json:"status,omitempty"`
	Region       string  `json:"region,omitempty"`
	ErrorRatePct float64 `json:"errorRatePct,omitempty"`
	Found        bool    `json:"found"`
}

var serviceFleet = map[string]ServiceStatusResult{
	"checkout-api":    {Service: "checkout-api", Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2, Found: true},
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01, Found: true},
	"search-indexer":  {Service: "search-indexer", Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3, Found: true},
	"auth-gateway":    {Service: "auth-gateway", Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5, Found: true},
}

func getServiceStatus(_ context.Context, _ *mcp.CallToolRequest, args ServiceStatusArgs) (*mcp.CallToolResult, ServiceStatusResult, error) {
	if r, ok := serviceFleet[args.Service]; ok {
		return nil, r, nil
	}
	return nil, ServiceStatusResult{Service: args.Service, Found: false}, nil
}

// badSchemaGetServiceStatus is get_service_status's handler in "badschema"
// mode, registered through the LOW-LEVEL mcp.ToolHandler (mcp/tool.go:30):
// no automatic unmarshaling, no validation, no automatic StructuredContent —
// all of that is "the caller's responsibility" per that type's own doc
// comment, which is precisely why this path can ship the broken schema the
// generic mcp.AddTool would have rejected.
func badSchemaGetServiceStatus(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args ServiceStatusArgs
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
	}
	r, ok := serviceFleet[args.Service]
	if !ok {
		r = ServiceStatusResult{Service: args.Service, Found: false}
	}
	return &mcp.CallToolResult{StructuredContent: r}, nil
}

// crashOnRestart is restart_service's handler in "crash" mode: it never
// returns a result. The go-sdk does not recover() around tool handlers
// (checked: no recover() anywhere in mcp/server.go or mcp/session.go), so an
// unhandled panic here is fatal to the whole process by Go's own default
// behavior — the same outcome os.Exit(1) would produce, but recognized by
// the compiler as a terminating statement (no unreachable code after it).
// Either way, the pending response to THIS call never reaches the client:
// from the other side of the pipe, the server simply stops existing
// mid-request.
func crashOnRestart(_ context.Context, _ *mcp.CallToolRequest, _ ServiceStatusArgs) (*mcp.CallToolResult, ServiceStatusResult, error) {
	panic("crashOnRestart: deliberately killing the server process mid-call (Lab 17 Exercício 4)")
}

// newBrokenServer builds the misbehaving server for mode ("badschema" or
// "crash", any other value also falls back to "badschema").
func newBrokenServer(mode string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "broken_fleet_server", Version: "v1.0.0"}, nil)

	if mode == "crash" {
		mcp.AddTool(server, &mcp.Tool{
			Name:        "get_service_status",
			Description: "Returns the current status, region and error rate for one service in the fleet.",
		}, getServiceStatus)
		mcp.AddTool(server, &mcp.Tool{
			Name:        "restart_service",
			Description: "Restarts one service in the fleet. DELIBERATELY BROKEN for Lab 17 Exercício 4: this handler always crashes the whole process.",
		}, crashOnRestart)
		return server
	}

	// "badschema" (default): the top-level schema says "type": "object", so
	// Server.AddTool's own check (mcp/server.go:238-261) is satisfied — the
	// break is one level down, in "properties.service.type", which nothing
	// on the server side ever inspects.
	server.AddTool(&mcp.Tool{
		Name:        "get_service_status",
		Description: "Returns the current status of a service. DELIBERATELY BROKEN for Lab 17 Exercício 4: the schema below is not valid JSON Schema.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"service": map[string]any{
					"type": "this-is-not-a-real-json-schema-type",
				},
			},
			"required": []string{"service"},
		},
	}, badSchemaGetServiceStatus)
	return server
}

// runMCPServer runs newBrokenServer(mode) over stdio. See main.go's
// dispatch for how mode is chosen.
func runMCPServer(ctx context.Context, mode string) error {
	return newBrokenServer(mode).Run(ctx, &mcp.StdioTransport{})
}
