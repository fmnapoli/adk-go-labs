package main

import (
	"strings"
	"testing"
)

func TestInvestigateMetrics(t *testing.T) {
	tests := []struct {
		service    string
		wantSubstr string
	}{
		{"checkout-api", "degraded"},
		{"auth-gateway", "outage"},
		{"payments-worker", "healthy"},
		{"unknown-service", "unknown service"},
	}
	for _, tc := range tests {
		f := investigateMetrics(tc.service)
		if f.Investigator != investigatorMetrics {
			t.Errorf("investigateMetrics(%q).Investigator = %q, want %q", tc.service, f.Investigator, investigatorMetrics)
		}
		if !strings.Contains(f.Detail, tc.wantSubstr) {
			t.Errorf("investigateMetrics(%q).Detail = %q, want it to contain %q", tc.service, f.Detail, tc.wantSubstr)
		}
	}
}

func TestInvestigateDeploys(t *testing.T) {
	tests := []struct {
		service    string
		wantSubstr string
	}{
		{"checkout-api", "INCIDENT-LINKED"},
		{"auth-gateway", "not incident-linked"},
		{"unknown-service", "unknown service"},
	}
	for _, tc := range tests {
		f := investigateDeploys(tc.service)
		if f.Investigator != investigatorDeploys {
			t.Errorf("investigateDeploys(%q).Investigator = %q, want %q", tc.service, f.Investigator, investigatorDeploys)
		}
		if !strings.Contains(f.Detail, tc.wantSubstr) {
			t.Errorf("investigateDeploys(%q).Detail = %q, want it to contain %q", tc.service, f.Detail, tc.wantSubstr)
		}
	}
}

// TestFindingsFromJoin_DeterministicRegardlessOfOrder guards the exact bug
// Lab 09's TestMerge_DeterministicRegardlessOfOrder guards: Go map iteration
// order is randomized, so findingsFromJoin must not depend on it.
func TestFindingsFromJoin_DeterministicRegardlessOfOrder(t *testing.T) {
	metrics := Finding{Investigator: investigatorMetrics, Service: "checkout-api", Detail: "m"}
	deploys := Finding{Investigator: investigatorDeploys, Service: "checkout-api", Detail: "d"}

	inputs := []map[string]any{
		{investigatorMetrics: metrics, investigatorDeploys: deploys},
		{investigatorDeploys: deploys, investigatorMetrics: metrics},
	}
	for _, in := range inputs {
		got, err := findingsFromJoin(in)
		if err != nil {
			t.Fatalf("findingsFromJoin(%v): %v", in, err)
		}
		if len(got) != 2 || got[0].Investigator != investigatorMetrics || got[1].Investigator != investigatorDeploys {
			t.Errorf("findingsFromJoin(%v) = %v, want [metrics, deploys] in that order", in, got)
		}
	}
}

func TestFindingsFromJoin_WrongCount(t *testing.T) {
	if _, err := findingsFromJoin(map[string]any{investigatorMetrics: Finding{}}); err == nil {
		t.Error("findingsFromJoin with 1 entry: want an error, got nil")
	}
}

func TestFindingsFromJoin_WrongType(t *testing.T) {
	in := map[string]any{investigatorMetrics: "not a Finding", investigatorDeploys: Finding{}}
	if _, err := findingsFromJoin(in); err == nil {
		t.Error("findingsFromJoin with a non-Finding value: want an error, got nil")
	}
}

func TestRunbookQuery(t *testing.T) {
	a := Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2}
	want := "checkout-api latency"
	if got := runbookQuery(a); got != want {
		t.Errorf("runbookQuery(%+v) = %q, want %q", a, got, want)
	}
}
