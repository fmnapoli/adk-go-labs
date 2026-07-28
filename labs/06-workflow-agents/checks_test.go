package main

import "testing"

func TestRunPreflightChecks_KnownService(t *testing.T) {
	tests := []struct {
		name           string
		service        string // as a user would type it — case/whitespace vary
		wantChecks     int
		wantFleetOK    bool // "fleet_status" check
		wantIncidentOK bool // "recent_deploy_incident" check
	}{
		{
			name:           "checkout-api está degradado e tem postmortem de deploy recente",
			service:        "checkout-api",
			wantChecks:     3,
			wantFleetOK:    false, // status "degraded" no fixture, não "healthy"
			wantIncidentOK: false, // postmortem-2026-05-checkout-deploy.md
		},
		{
			name:           "auth-gateway está em outage",
			service:        "  AUTH-gateway ", // trim/lower, igual a lookupServiceStatus do lab 01
			wantChecks:     3,
			wantFleetOK:    false,
			wantIncidentOK: true, // não tem postmortem de DEPLOY (o dele é de cache JWKS)
		},
		{
			name:           "payments-worker está saudável",
			service:        "payments-worker",
			wantChecks:     3,
			wantFleetOK:    true,
			wantIncidentOK: true,
		},
		{
			name:           "search-indexer está saudável",
			service:        "search-indexer",
			wantChecks:     3,
			wantFleetOK:    true,
			wantIncidentOK: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runPreflightChecks(tc.service)
			if len(got) != tc.wantChecks {
				t.Fatalf("runPreflightChecks(%q) = %d checks, want %d: %+v", tc.service, len(got), tc.wantChecks, got)
			}

			byName := make(map[string]CheckResult, len(got))
			for _, c := range got {
				if c.Detail == "" {
					t.Errorf("check %q has empty Detail", c.Name)
				}
				byName[c.Name] = c
			}

			fleet, ok := byName["fleet_status"]
			if !ok {
				t.Fatal("missing \"fleet_status\" check")
			}
			if fleet.Passed != tc.wantFleetOK {
				t.Errorf("fleet_status.Passed = %v, want %v (detail: %s)", fleet.Passed, tc.wantFleetOK, fleet.Detail)
			}

			incident, ok := byName["recent_deploy_incident"]
			if !ok {
				t.Fatal("missing \"recent_deploy_incident\" check")
			}
			if incident.Passed != tc.wantIncidentOK {
				t.Errorf("recent_deploy_incident.Passed = %v, want %v (detail: %s)", incident.Passed, tc.wantIncidentOK, incident.Detail)
			}

			if _, ok := byName["runbook_on_file"]; !ok {
				t.Fatal("missing \"runbook_on_file\" check")
			}
		})
	}
}

func TestRunPreflightChecks_UnknownService(t *testing.T) {
	got := runPreflightChecks("payment-gateway-legacy")
	if len(got) != 1 {
		t.Fatalf("runPreflightChecks(unknown) = %d checks, want exactly 1: %+v", len(got), got)
	}
	if got[0].Passed {
		t.Errorf("runPreflightChecks(unknown)[0].Passed = true, want false")
	}
	if got[0].Detail == "" {
		t.Error("runPreflightChecks(unknown)[0].Detail is empty, want an explanation")
	}
}

func TestSummarize(t *testing.T) {
	tests := []struct {
		name        string
		results     []CheckResult
		wantPassed  int
		wantFailed  int
		wantBlocked bool
	}{
		{
			name:        "slice vazio não entra em pânico",
			results:     nil,
			wantPassed:  0,
			wantFailed:  0,
			wantBlocked: false,
		},
		{
			name: "todos passam",
			results: []CheckResult{
				{Name: "fleet_status", Passed: true, Detail: "d1"},
				{Name: "runbook_on_file", Passed: true, Detail: "d2"},
			},
			wantPassed:  2,
			wantFailed:  0,
			wantBlocked: false,
		},
		{
			name: "check não-crítico falha, não bloqueia",
			results: []CheckResult{
				{Name: "fleet_status", Passed: true, Detail: "d1"},
				{Name: "recent_deploy_incident", Passed: false, Detail: "d2"},
			},
			wantPassed:  1,
			wantFailed:  1,
			wantBlocked: false,
		},
		{
			name: "check crítico falha, bloqueia",
			results: []CheckResult{
				{Name: "fleet_status", Passed: false, Detail: "d1"},
				{Name: "runbook_on_file", Passed: true, Detail: "d2"},
			},
			wantPassed:  1,
			wantFailed:  1,
			wantBlocked: true,
		},
		{
			name: "serviço desconhecido (service_known crítico) bloqueia",
			results: []CheckResult{
				{Name: "service_known", Passed: false, Detail: "d1"},
			},
			wantPassed:  0,
			wantFailed:  1,
			wantBlocked: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			passed, failed, blocking := summarize(tc.results)
			if passed != tc.wantPassed || failed != tc.wantFailed || blocking != tc.wantBlocked {
				t.Errorf("summarize(%+v) = (%d, %d, %v), want (%d, %d, %v)",
					tc.results, passed, failed, blocking, tc.wantPassed, tc.wantFailed, tc.wantBlocked)
			}
		})
	}
}

// TestSummarize_MatchesRunPreflightChecks amarra summarize a runPreflightChecks
// para os 4 serviços do fixture, com os totais esperados calculados à mão a
// partir da Teoria (README) — não só os componentes isolados acima.
func TestSummarize_MatchesRunPreflightChecks(t *testing.T) {
	tests := []struct {
		service     string
		wantPassed  int
		wantFailed  int
		wantBlocked bool
	}{
		// degraded (fleet_status falha) + postmortem de deploy (recent_deploy_incident falha)
		{service: "checkout-api", wantPassed: 1, wantFailed: 2, wantBlocked: true},
		// outage (fleet_status falha), mas sem postmortem de DEPLOY
		{service: "auth-gateway", wantPassed: 2, wantFailed: 1, wantBlocked: true},
		{service: "payments-worker", wantPassed: 3, wantFailed: 0, wantBlocked: false},
		{service: "search-indexer", wantPassed: 3, wantFailed: 0, wantBlocked: false},
		{service: "nao-existe", wantPassed: 0, wantFailed: 1, wantBlocked: true},
	}

	for _, tc := range tests {
		t.Run(tc.service, func(t *testing.T) {
			passed, failed, blocking := summarize(runPreflightChecks(tc.service))
			if passed != tc.wantPassed || failed != tc.wantFailed || blocking != tc.wantBlocked {
				t.Errorf("summarize(runPreflightChecks(%q)) = (%d, %d, %v), want (%d, %d, %v)",
					tc.service, passed, failed, blocking, tc.wantPassed, tc.wantFailed, tc.wantBlocked)
			}
		})
	}
}
