package main

import (
	"context"
	"fmt"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// investigatorMetrics/investigatorDeploys name both the fan-out node
// (main.go) and Finding.Investigator — same overlap Lab 09 exploits so the
// JoinNode's map[string]any (keyed by predecessor NODE name,
// join_node.go:30) already comes indexed by these exact strings, with no
// translation table anywhere.
const (
	investigatorMetrics = "metrics"
	investigatorDeploys = "deploys"
)

// Finding is one investigator's independent conclusion — Lab 09's type,
// restated here (package main cannot import package main).
type Finding struct {
	Investigator string
	Service      string
	Detail       string
}

// metricsFixture/deployFixture are Lab 09's fixtures, copied verbatim
// (labs/09-fanout-fanin/investigators.go) — same numbers as
// labs/01-tools/sre.go's serviceFleet, same deploy history. Intentional
// duplication, same convention as every other lab in this module.
var metricsFixture = map[string]struct {
	Status       string
	Region       string
	ErrorRatePct float64
}{
	"checkout-api":    {Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2},
	"payments-worker": {Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01},
	"search-indexer":  {Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3},
	"auth-gateway":    {Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5},
}

var deployFixture = map[string]struct {
	Version        string
	DeployedAt     string
	IncidentLinked bool
	Note           string
}{
	"checkout-api": {
		Version: "v4.18.0", DeployedAt: "2026-05-04 09:14 UTC", IncidentLinked: true,
		Note: "nil promo.Rules dereference in pricing.Calculator.ApplyDiscount; rolled back to v4.17.3",
	},
	"auth-gateway": {
		Version: "v2.9.1", DeployedAt: "2026-02-20 10:00 UTC", IncidentLinked: false,
		Note: "no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy",
	},
	"payments-worker": {
		Version: "v1.4.2", DeployedAt: "2026-04-10 08:00 UTC", IncidentLinked: false,
		Note: "stable, no incident-linked deploy on record",
	},
	"search-indexer": {
		Version: "v3.0.5", DeployedAt: "2026-01-15 12:00 UTC", IncidentLinked: false,
		Note: "stable, no incident-linked deploy on record",
	},
}

// investigateMetrics/investigateDeploys are pure — no agent.Context, no I/O
// — exactly Lab 09's shape. The graph nodes in main.go are thin
// FunctionNode wrappers around these two calls, run concurrently.
func investigateMetrics(service string) Finding {
	m, ok := metricsFixture[service]
	if !ok {
		return Finding{Investigator: investigatorMetrics, Service: service, Detail: "unknown service — no metrics on record"}
	}
	return Finding{
		Investigator: investigatorMetrics,
		Service:      service,
		Detail:       fmt.Sprintf("%s, %.2f%% error rate (%s)", m.Status, m.ErrorRatePct, m.Region),
	}
}

func investigateDeploys(service string) Finding {
	d, ok := deployFixture[service]
	if !ok {
		return Finding{Investigator: investigatorDeploys, Service: service, Detail: "unknown service — no deploy history on record"}
	}
	incident := "not incident-linked"
	if d.IncidentLinked {
		incident = "INCIDENT-LINKED"
	}
	return Finding{
		Investigator: investigatorDeploys,
		Service:      service,
		Detail:       fmt.Sprintf("%s deployed %s (%s) — %s", d.Version, d.DeployedAt, incident, d.Note),
	}
}

// findingsFromJoin converts the JoinNode's aggregated map[string]any
// (main.go's joinNode, fed by exactly metricsNode/deploysNode) into a
// deterministically-ordered []Finding — same "sort by a compile-time-fixed
// key" discipline Lab 09's merge uses, for the same reason: Go map
// iteration order is randomized per spec, and this slice becomes part of
// what the grader agent reads, so its order should not depend on scheduler
// timing.
func findingsFromJoin(gathered map[string]any) ([]Finding, error) {
	if len(gathered) != 2 {
		return nil, fmt.Errorf("findingsFromJoin: expected 2 findings from the join barrier (metrics, deploys), got %d", len(gathered))
	}
	findings := make([]Finding, 0, len(gathered))
	for name, v := range gathered {
		f, ok := v.(Finding)
		if !ok {
			return nil, fmt.Errorf("findingsFromJoin: investigator %q produced %T, want Finding", name, v)
		}
		findings = append(findings, f)
	}
	// Fixed order (metrics, then deploys) regardless of map iteration order —
	// investigatorMetrics < investigatorDeploys alphabetically doesn't hold
	// ("deploys" < "metrics"), so this sorts explicitly rather than relying
	// on string comparison to happen to match the desired order.
	if len(findings) == 2 && findings[0].Investigator != investigatorMetrics {
		findings[0], findings[1] = findings[1], findings[0]
	}
	return findings, nil
}

// runbookQuery builds the search query the runbooks investigator hands to
// rag.Retriever — the alert's own vocabulary (service + message), same idea
// as Lab 12/13's search_runbooks tool, just built from an Alert instead of
// typed by a human.
func runbookQuery(a Alert) string {
	return fmt.Sprintf("%s %s", a.Service, a.Message)
}

// searchRunbooks retrieves topK runbook chunks for query via retriever —
// the hybrid-search-plus-rerank rag.Retriever built in main.go
// (rag.NewHybridStore + rag.NewRerankingRetriever, Lab 12's pattern). Kept
// as a standalone function, not inlined into the node closure in main.go,
// so it is reusable (and independently readable) from both the first pass
// and the retry pass — see retrieveRunbooksNode.
func searchRunbooks(ctx context.Context, retriever rag.Retriever, query string, topK int) ([]rag.Result, error) {
	results, err := retriever.Retrieve(ctx, query, topK)
	if err != nil {
		return nil, fmt.Errorf("searchRunbooks: %w", err)
	}
	return results, nil
}
