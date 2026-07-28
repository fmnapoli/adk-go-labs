// investigators.go is copied verbatim from labs/09-fanout-fanin/investigators.go
// (Finding, the three fixtures, merge and renderReport — nothing here is
// specific to telemetry). Lab 18's point is what OpenTelemetry sees while this
// graph runs, not the investigation content itself, so reusing the exact
// fixture makes the graph structure — and the fan-out span tree it produces —
// immediately recognizable from Lab 09 instead of asking the reader to learn
// a new domain on top of a new observability concept. The only thing this lab
// changes is *how slow* each investigator is (main.go wraps each one in
// time.Sleep, mirroring labs/09-fanout-fanin/investigators_test.go's slow()
// helper) — investigateMetrics/Deploys/Dependencies below stay pure and
// instant, exactly like the original.
package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	investigatorMetrics      = "metrics"
	investigatorDeploys      = "deploys"
	investigatorDependencies = "dependencies"
)

// Finding is one investigator's independent conclusion about one service.
type Finding struct {
	Investigator string
	Service      string
	Detail       string
}

// Report is what the consolidator (main.go) produces from three Findings.
type Report struct {
	Service  string
	Findings []Finding
}

// parseService validates the raw input this lab's dispatch node receives.
func parseService(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("expected a service name, got empty input")
	}
	return s, nil
}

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

var dependencyFixture = map[string][]string{
	"auth-gateway":    {"checkout-api", "payments-worker"},
	"checkout-api":    {},
	"payments-worker": {},
	"search-indexer":  {},
}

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

func merge(findings []Finding) Report {
	if len(findings) == 0 {
		return Report{}
	}
	sorted := make([]Finding, len(findings))
	copy(sorted, findings)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Investigator < sorted[j].Investigator })
	return Report{Service: sorted[0].Service, Findings: sorted}
}

func renderReport(r Report) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "REPORT: %s\n", r.Service)
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "- %s: %s\n", f.Investigator, f.Detail)
	}
	return strings.TrimRight(sb.String(), "\n")
}
