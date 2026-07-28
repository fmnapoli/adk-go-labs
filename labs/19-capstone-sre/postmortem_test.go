package main

import (
	"strings"
	"testing"
)

func TestParsePostmortem(t *testing.T) {
	tests := []struct {
		name    string
		in      any
		want    Postmortem
		wantErr bool
	}{
		{
			name: "map completo (forma real de AgentNode com OutputSchema)",
			in: map[string]any{
				"title": "checkout-api latency spike", "severity": "SEV2", "service": "checkout-api",
				"summary": "latency climbed", "rootCause": "connection pool exhausted",
				"nextSteps": []any{"raise pool size", "add circuit breaker"},
			},
			want: Postmortem{
				Title: "checkout-api latency spike", Severity: "SEV2", Service: "checkout-api",
				Summary: "latency climbed", RootCause: "connection pool exhausted",
				NextSteps: []string{"raise pool size", "add circuit breaker"},
			},
		},
		{
			name: "string JSON (fallback defensivo)",
			in:   `{"title":"t","severity":"SEV1","service":"auth-gateway","summary":"s","rootCause":"r","nextSteps":["x"]}`,
			want: Postmortem{Title: "t", Severity: "SEV1", Service: "auth-gateway", Summary: "s", RootCause: "r", NextSteps: []string{"x"}},
		},
		{
			name:    "título vazio é rejeitado",
			in:      map[string]any{"title": "", "severity": "SEV1", "service": "x", "summary": "s", "rootCause": "r", "nextSteps": []any{}},
			wantErr: true,
		},
		{
			name:    "severity fora do enum é rejeitada",
			in:      map[string]any{"title": "t", "severity": "P1", "service": "x", "summary": "s", "rootCause": "r", "nextSteps": []any{}},
			wantErr: true,
		},
		{
			name:    "service vazio é rejeitado",
			in:      map[string]any{"title": "t", "severity": "SEV1", "service": "", "summary": "s", "rootCause": "r", "nextSteps": []any{}},
			wantErr: true,
		},
		{
			name:    "JSON malformado",
			in:      "not json",
			wantErr: true,
		},
		{
			name:    "tipo inesperado",
			in:      42,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parsePostmortem(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parsePostmortem(%#v) = %+v, nil, want an error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parsePostmortem(%#v) unexpected error: %v", tc.in, err)
			}
			if got.Title != tc.want.Title || got.Severity != tc.want.Severity || got.Service != tc.want.Service ||
				got.Summary != tc.want.Summary || got.RootCause != tc.want.RootCause || len(got.NextSteps) != len(tc.want.NextSteps) {
				t.Errorf("parsePostmortem(%#v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestRenderPostmortem_IncludesActionAndOutcome(t *testing.T) {
	p := Postmortem{
		Title: "auth-gateway outage", Severity: "SEV1", Service: "auth-gateway",
		Summary: "s", RootCause: "r", NextSteps: []string{"step1"},
		Action: actionRestartService, ActionOutcome: OutcomeExecuted,
	}
	got := renderPostmortem(p)
	for _, want := range []string{"auth-gateway outage", "SEV1", actionRestartService, OutcomeExecuted, "step1"} {
		if !strings.Contains(got, want) {
			t.Errorf("renderPostmortem output missing %q:\n%s", want, got)
		}
	}
}

func TestRenderPostmortem_NoActionUsesActionNone(t *testing.T) {
	p := Postmortem{Title: "t", Severity: "SEV4", Service: "x", Summary: "s", RootCause: "r", ActionOutcome: OutcomeInsufficientEvidence}
	got := renderPostmortem(p)
	if !strings.Contains(got, actionNone) {
		t.Errorf("renderPostmortem with empty Action should render %q, got:\n%s", actionNone, got)
	}
}
