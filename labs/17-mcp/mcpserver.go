// mcpserver.go builds and runs the MCP server this lab talks to:
// sre_fleet_server, three tools over the same SRE fixtures Lab 01 introduced
// (labs/01-tools/sre.go's serviceFleet, duplicated here — see main.go's
// package doc comment for why) plus a runbook summary index paraphrased from
// labs/05-rag-fundamentos/corpus/*.md.
//
// This is not a library the agent imports. It is a SEPARATE PROCESS: `go run
// ./labs/17-mcp mcpserver` runs ONLY this file's runMCPServer over stdio,
// nothing else — main.go's own binary re-execs itself with that argument as
// a subprocess (mcp.CommandTransport, main.go's selfTransport) and talks MCP
// to it over stdin/stdout, newline-delimited JSON-RPC
// (github.com/modelcontextprotocol/go-sdk/mcp.CommandTransport,
// reference/adk-go's own go.mod pins this at v1.4.1, already in this
// module's graph transitively via google.golang.org/adk/v2 — see go.mod).
package main

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// --- Fixtures ----------------------------------------------------------

// ServiceStatusArgs/Result and serviceFleet mirror labs/01-tools/sre.go's
// shape and values — duplicated on purpose, same convention every lab's
// package main follows (a package main cannot import another package main;
// Labs 02, 14, 15, 16 all duplicate this same fleet independently).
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

// RunbookArgs/Result and runbookIndex paraphrase
// labs/05-rag-fundamentos/corpus/*.md's four runbooks. The text is NOT read
// from disk — this server may run as a subprocess from any working
// directory (go run ./labs/17-mcp spawns it via os.Executable(), whose
// working directory is whatever the shell's was, not the repo root) — it is
// copied by hand from the same fixtures Lab 05 indexes for real with
// embeddings.
type RunbookArgs struct {
	Topic string `json:"topic" jsonschema:"Runbook topic slug: checkout-latency, kafka-consumer-lag, postgres-connection-pool, or certificate-rotation"`
}

type RunbookResult struct {
	Topic   string `json:"topic"`
	Source  string `json:"source,omitempty"`
	Summary string `json:"summary,omitempty"`
	Found   bool   `json:"found"`
}

var runbookIndex = map[string]RunbookResult{
	"checkout-latency": {
		Topic:  "checkout-latency",
		Source: "runbook-checkout-latency.md",
		Found:  true,
		Summary: "checkout-api p99 latency degradation under load, most commonly during traffic surges. " +
			"Symptom: p99 > 4000ms sustained for 3+ minutes, alert CheckoutAPIHighP99Latency.",
	},
	"kafka-consumer-lag": {
		Topic:  "kafka-consumer-lag",
		Source: "runbook-kafka-consumer-lag.md",
		Found:  true,
		Summary: "search-indexer consumer lag on the catalog-updates Kafka topic, delaying search freshness " +
			"without raising the HTTP error rate. Symptom: kafka_consumergroup_lag > 50000 messages.",
	},
	"postgres-connection-pool": {
		Topic:  "postgres-connection-pool",
		Source: "runbook-postgres-connection-pool.md",
		Found:  true,
		Summary: "PgBouncer connection pool exhaustion behind any Postgres-backed service, most recently " +
			"payments-worker. Symptom: pgbouncer_pools_cl_waiting > 0 for 60+ seconds.",
	},
	"certificate-rotation": {
		Topic:  "certificate-rotation",
		Source: "runbook-certificate-rotation.md",
		Found:  true,
		Summary: "auth-gateway mTLS certificate rotation that completes on the CA side but does not propagate " +
			"to every pod. Symptom: mTLS handshake failures on a SUBSET of pods, not cluster-wide.",
	},
}

func getRunbook(_ context.Context, _ *mcp.CallToolRequest, args RunbookArgs) (*mcp.CallToolResult, RunbookResult, error) {
	if r, ok := runbookIndex[args.Topic]; ok {
		return nil, r, nil
	}
	return nil, RunbookResult{Topic: args.Topic, Found: false}, nil
}

// RestartServiceArgs/Result back the one MUTATING tool this server exposes —
// see main.go's beforeToolGuard, which vetoes it for protectedService before
// this handler ever runs.
type RestartServiceArgs struct {
	Service string `json:"service" jsonschema:"Service name to restart, e.g. checkout-api, auth-gateway"`
}

type RestartServiceResult struct {
	Service   string `json:"service"`
	Restarted bool   `json:"restarted"`
	Message   string `json:"message"`
}

func restartService(_ context.Context, _ *mcp.CallToolRequest, args RestartServiceArgs) (*mcp.CallToolResult, RestartServiceResult, error) {
	if _, ok := serviceFleet[args.Service]; !ok {
		return nil, RestartServiceResult{
			Service: args.Service,
			Message: "unknown service, nothing to restart",
		}, nil
	}
	return nil, RestartServiceResult{
		Service:   args.Service,
		Restarted: true,
		Message:   "restart signal sent (simulated — no real infra behind this lab)",
	}, nil
}

// --- Server --------------------------------------------------------------

// newFleetServer builds sre_fleet_server with its three tools, using the
// generic mcp.AddTool — which infers each tool's JSON Schema from the Go
// struct via github.com/google/jsonschema-go, reading the `jsonschema`
// struct tags above for property descriptions, and VALIDATES the resulting
// schema by calling Resolve() before the server ever accepts a call
// (mcp/server.go:466, inside toolForErr, mcp/server.go:285) — this is the
// well-behaved path. The broken exercise's server
// (solucao/exercicio-4-quebrado-mcp-server/mcpserver.go) deliberately uses
// the LOWER-level Server.AddTool instead, which skips exactly this
// validation — see that file's doc comment.
func newFleetServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "sre_fleet_server", Version: "v1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_service_status",
		Description: "Returns the current status, region and error rate for one service in the fleet.",
	}, getServiceStatus)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_runbook",
		Description: "Returns a short summary of the operational runbook for one known incident topic.",
	}, getRunbook)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "restart_service",
		Description: "Restarts one service in the fleet. Mutating and potentially disruptive — use with care.",
	}, restartService)
	return server
}

// runMCPServer runs newFleetServer() over stdio until ctx is cancelled or the
// client closes the connection (mcp.StdioTransport — mcp/transport.go:92-97
// — reads os.Stdin and writes os.Stdout; nothing else may write to stdout in
// this process, which is why every diagnostic in this file, if any were
// needed, would have to go to stderr instead). Invoked as `go run
// ./labs/17-mcp mcpserver` by main.go's own dispatch — never called directly
// by a human; there is no reason to run it outside a Transport.
func runMCPServer(ctx context.Context) error {
	return newFleetServer().Run(ctx, &mcp.StdioTransport{})
}
