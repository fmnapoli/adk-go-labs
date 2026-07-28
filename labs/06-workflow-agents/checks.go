package main

import (
	"fmt"
	"strings"
)

// CheckResult is one deploy preflight check outcome. It is deliberately the
// same shape a human on-call would read off a CI gate: a name, a pass/fail,
// and one line explaining why.
type CheckResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// fleetRecord mirrors the ServiceStatusResult fixture from
// labs/01-tools/sre.go (serviceFleet) — same 4 services, same Status/Region/
// ErrorRatePct values. It is duplicated here on purpose: labs/01-tools is
// `package main` and cannot be imported, and every lab's solucao/ is
// standalone by design (see labs/06-workflow-agents/solucao/README.md).
//
// runbooks names the corpus/ files from Lab 05 that back this service, so
// "runbook_on_file" below cites a real filename instead of a made-up one.
type fleetRecord struct {
	status       string // "healthy" | "degraded" | "outage"
	region       string
	errorRatePct float64
	runbooks     []string
}

var deployFleet = map[string]fleetRecord{
	"checkout-api": {
		status: "degraded", region: "sa-east-1", errorRatePct: 4.2,
		runbooks: []string{"runbook-checkout-latency.md", "postmortem-2026-05-checkout-deploy.md"},
	},
	"payments-worker": {
		status: "healthy", region: "sa-east-1", errorRatePct: 0.01,
		runbooks: []string{"runbook-postgres-connection-pool.md"},
	},
	"search-indexer": {
		status: "healthy", region: "us-east-1", errorRatePct: 0.3,
		runbooks: []string{"runbook-kafka-consumer-lag.md"},
	},
	"auth-gateway": {
		status: "outage", region: "sa-east-1", errorRatePct: 71.5,
		runbooks: []string{"runbook-certificate-rotation.md", "postmortem-2026-03-auth-outage.md"},
	},
}

// criticalChecks names the CheckResult.Name values that summarize treats as
// blocking when they fail. "fleet_status" and "service_known" gate the
// deploy; "recent_deploy_incident" and "runbook_on_file" are informational —
// worth surfacing to the user, never worth blocking on by themselves.
var criticalChecks = map[string]bool{
	"service_known": true,
	"fleet_status":  true,
}

// runPreflightChecks is a pure function over the deployFleet fixture: same
// input, same output, every time — no clock, no network, no LLM. It is the
// thing risk_assessor calls (wrapped as the check_deploy_readiness tool in
// main.go) instead of guessing whether a deploy is safe.
//
// An unknown service returns a single failed check explaining why, instead
// of an empty slice — an empty slice reads as "nothing to report", which is
// the wrong message for "I don't know this service".
func runPreflightChecks(service string) []CheckResult {
	key := strings.ToLower(strings.TrimSpace(service))
	fleet, ok := deployFleet[key]
	if !ok {
		return []CheckResult{{
			Name:   "service_known",
			Passed: false,
			Detail: fmt.Sprintf(
				"no fleet record for %q — known services: auth-gateway, checkout-api, payments-worker, search-indexer",
				service),
		}}
	}

	checks := []CheckResult{
		{
			Name:   "fleet_status",
			Passed: fleet.status == "healthy",
			Detail: fmt.Sprintf("%s is %s in %s (error rate %.2f%%)", key, fleet.status, fleet.region, fleet.errorRatePct),
		},
	}

	// checkout-api is the one service in the fixture with a postmortem about
	// a DEPLOY causing an outage (postmortem-2026-05-checkout-deploy.md — a
	// nil promo.Rules dereference in pricing.Calculator.ApplyDiscount). Its
	// own follow-up requires a canary stage before full rollout for changes
	// touching internal/pricing/, which is exactly what this check surfaces.
	// auth-gateway also has a postmortem (JWKS cache staleness), but that one
	// was NOT deploy-caused, so it does not fail this specific check.
	if key == "checkout-api" {
		checks = append(checks, CheckResult{
			Name:   "recent_deploy_incident",
			Passed: false,
			Detail: "postmortem-2026-05-checkout-deploy.md: v4.18.0 caused a SEV1 (nil promo.Rules " +
				"dereference in pricing.Calculator.ApplyDiscount). Follow-up requires a canary stage " +
				"(5% of traffic for 5 minutes) before full rollout for any change touching internal/pricing/.",
		})
	} else {
		checks = append(checks, CheckResult{
			Name:   "recent_deploy_incident",
			Passed: true,
			Detail: fmt.Sprintf("no deploy-caused incident on file for %s", key),
		})
	}

	checks = append(checks, CheckResult{
		Name:   "runbook_on_file",
		Passed: true,
		Detail: fmt.Sprintf("runbook(s) on file: %s", strings.Join(fleet.runbooks, ", ")),
	})

	return checks
}

// summarize counts a []CheckResult and decides whether the failures found
// are blocking. blocking is true only when a check whose Name is in
// criticalChecks failed — a failing "recent_deploy_incident" or
// "runbook_on_file" is worth reading, never worth blocking on alone.
//
// A nil or empty slice is a valid input (e.g. before any check ran) and
// returns (0, 0, false), not a panic.
func summarize(results []CheckResult) (passed, failed int, blocking bool) {
	for _, r := range results {
		if r.Passed {
			passed++
			continue
		}
		failed++
		if criticalChecks[r.Name] {
			blocking = true
		}
	}
	return passed, failed, blocking
}
