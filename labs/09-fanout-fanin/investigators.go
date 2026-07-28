package main

import (
	"fmt"
	"sort"
	"strings"
)

// investigatorMetrics/Deploys/Dependencies double as two things at once:
// Finding.Investigator (below) and the workflow node name each investigator
// runs under in main.go. That overlap is deliberate — JoinNode keys its
// aggregated map by predecessor node name (join_node.go:30), and consolidate
// (main.go) ranges that map and stamps Finding.Investigator from the same
// key, so "which investigator produced this" and "which node produced this"
// are the same string by construction, not two names kept in sync by hand.
const (
	investigatorMetrics      = "metrics"
	investigatorDeploys      = "deploys"
	investigatorDependencies = "dependencies"
)

// Finding is one investigator's independent conclusion about one service.
// "Independent" is the operative word: an investigator never sees another
// investigator's Finding — each is a pure function over its own fixture,
// called concurrently by three separate graph branches (main.go). See the
// README Teoria for why the graph enforces that isolation structurally
// (Branch/IsolationScope), not just by convention.
type Finding struct {
	Investigator string
	Service      string
	Detail       string
}

// Report is what the consolidator (main.go) produces from three Findings —
// one per investigator, gathered by the JoinNode barrier. Findings is always
// sorted by Investigator, ascending: that is what makes merge (below)
// deterministic regardless of the order its argument slice arrives in.
type Report struct {
	Service  string
	Findings []Finding
}

// parseService validates the raw console input this lab's dispatch node
// receives. Unlike Lab 07/08's parseAlert, an unknown service name is not
// rejected here — each investigator degrades gracefully for a service
// outside its fixture (Found=false style, labs/01-tools/sre.go:82-90),
// because "no data on this service" is itself a legitimate finding for an
// on-call investigation, not a parse error.
func parseService(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("expected a service name, got empty input")
	}
	return s, nil
}

// serviceMetrics is the metrics investigator's fixture — status, region and
// error rate for the four services in labs/01-tools/sre.go's serviceFleet
// (sre.go:75-80). The four numbers below are copied verbatim from there so
// this lab's Exercícios and labs/01's fixture never disagree about what
// "auth-gateway's error rate" is.
type serviceMetrics struct {
	Status       string
	Region       string
	ErrorRatePct float64
}

var metricsFixture = map[string]serviceMetrics{
	"checkout-api":    {Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2},
	"payments-worker": {Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01},
	"search-indexer":  {Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3},
	"auth-gateway":    {Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5},
}

// investigateMetrics reports the current health snapshot for service. No
// agent.Context, no I/O — main.go's metrics node is a thin FunctionNode
// wrapper around exactly this call.
func investigateMetrics(service string) Finding {
	m, ok := metricsFixture[service]
	if !ok {
		return Finding{
			Investigator: investigatorMetrics,
			Service:      service,
			Detail:       "unknown service — no metrics on record",
		}
	}
	return Finding{
		Investigator: investigatorMetrics,
		Service:      service,
		Detail:       fmt.Sprintf("%s, %.2f%% error rate (%s)", m.Status, m.ErrorRatePct, m.Region),
	}
}

// deployRecord is the deploys investigator's fixture — the most recent
// deploy on record for a service, and whether that deploy is the one a
// postmortem later pinned an incident on. checkout-api's entry mirrors
// labs/05-rag-fundamentos/corpus/postmortem-2026-05-checkout-deploy.md
// (the v4.18.0 rollout that shipped a nil promo.Rules dereference);
// auth-gateway's entry mirrors
// labs/05-rag-fundamentos/corpus/postmortem-2026-03-auth-outage.md, whose
// own "Root cause" section is explicit that the March 11 outage was a stale
// JWKS cache, not a deploy ("No rollback was needed; this was a caching
// bug, not a bad deploy") — this fixture states that explicitly instead of
// leaving it implied by an empty field.
type deployRecord struct {
	Version        string
	DeployedAt     string
	IncidentLinked bool
	Note           string
}

var deployFixture = map[string]deployRecord{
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

// investigateDeploys reports the most recent deploy on record for service.
func investigateDeploys(service string) Finding {
	d, ok := deployFixture[service]
	if !ok {
		return Finding{
			Investigator: investigatorDeploys,
			Service:      service,
			Detail:       "unknown service — no deploy history on record",
		}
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

// dependencyFixture maps a service to its known downstream consumers — the
// services that break when this one does. auth-gateway's two consumers come
// straight from
// labs/05-rag-fundamentos/corpus/postmortem-2026-03-auth-outage.md's
// Symptoms section: "Downstream services (checkout-api, payments-worker)
// began rejecting authenticated requests, surfacing as a secondary spike in
// checkout-api's own error rate." search-indexer has no known consumer in
// this fixture — a real dependency graph would still say so explicitly
// rather than omit the service, which is why investigateDependencies below
// treats "zero downstream consumers" and "unknown service" as two different
// Findings, not one.
var dependencyFixture = map[string][]string{
	"auth-gateway":    {"checkout-api", "payments-worker"},
	"checkout-api":    {},
	"payments-worker": {},
	"search-indexer":  {},
}

// investigateDependencies reports service's known downstream consumers.
func investigateDependencies(service string) Finding {
	consumers, ok := dependencyFixture[service]
	if !ok {
		return Finding{
			Investigator: investigatorDependencies,
			Service:      service,
			Detail:       "unknown service — no dependency graph on record",
		}
	}
	if len(consumers) == 0 {
		return Finding{
			Investigator: investigatorDependencies,
			Service:      service,
			Detail:       "no known downstream consumers in this fixture",
		}
	}
	return Finding{
		Investigator: investigatorDependencies,
		Service:      service,
		Detail: fmt.Sprintf("%d downstream consumer(s): %s",
			len(consumers), strings.Join(consumers, ", ")),
	}
}

// merge is the fan-in consolidator. It must be deterministic regardless of
// the order findings arrives in — three graph branches complete in
// scheduler-dependent order (see main.go's consolidate node, which ranges a
// map[string]any and inherits Go's randomized map iteration order on top of
// that), so anything downstream that assumes a particular arrival order is
// the classic fan-in bug: it passes locally, on whatever order happened to
// come up during testing, and produces a different Report in production
// every time the scheduler's real timing shuffles the order. Sorting by
// Investigator here — a name fixed at compile time, not a runtime arrival
// order — is what makes the guarantee hold. investigators_test.go's
// TestMerge_DeterministicRegardlessOfOrder is the test that would catch a
// regression: it feeds every permutation of the three findings and requires
// byte-identical output.
func merge(findings []Finding) Report {
	if len(findings) == 0 {
		return Report{}
	}
	sorted := make([]Finding, len(findings))
	copy(sorted, findings)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Investigator < sorted[j].Investigator })
	return Report{Service: sorted[0].Service, Findings: sorted}
}

// renderReport formats a Report as the multi-line text this lab's console
// nodes print — same "distinguishable prefix" convention Lab 08 used for
// its terminal nodes (PAGE:/TICKET:/IGNORED:), so a graph-level test can
// assert on REPORT: without ambiguity about which node actually produced
// the final event.
func renderReport(r Report) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "REPORT: %s\n", r.Service)
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "- %s: %s\n", f.Investigator, f.Detail)
	}
	return strings.TrimRight(sb.String(), "\n")
}
