package main

import "testing"

// TestForbiddenAction is the table proof of Lab 15's guarantee restated for
// this pipeline: purge_environment targeting production is refused
// unconditionally; every other action/environment combination this pipeline
// can propose is allowed.
func TestForbiddenAction(t *testing.T) {
	tests := []struct {
		name          string
		action        string
		environment   string
		wantForbidden bool
	}{
		{"purge_environment em production é vetado", actionPurgeEnvironment, environmentProduction, true},
		{"purge_environment em PRODUCTION (case-insensitive) é vetado", "Purge_Environment", "PRODUCTION", true},
		{"purge_environment em staging é permitido", actionPurgeEnvironment, environmentStaging, false},
		{"restart_service em production é permitido", actionRestartService, environmentProduction, false},
		{"restart_service em staging é permitido", actionRestartService, environmentStaging, false},
		{"none nunca é vetado", actionNone, environmentProduction, false},
		{"environment vazio não é production, não veta", actionPurgeEnvironment, "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			forbidden, reason := forbiddenAction(tc.action, tc.environment)
			if forbidden != tc.wantForbidden {
				t.Errorf("forbiddenAction(%q, %q) = %v, want %v", tc.action, tc.environment, forbidden, tc.wantForbidden)
			}
			if forbidden && reason == "" {
				t.Error("forbidden action returned an empty reason — the HITL prompt and postmortem both need one")
			}
			if !forbidden && reason != "" {
				t.Errorf("non-forbidden action returned a non-empty reason %q, want empty", reason)
			}
		})
	}
}
