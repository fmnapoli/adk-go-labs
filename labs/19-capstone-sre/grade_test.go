package main

import "testing"

// TestDecideGradeRoute exhaustively covers decideGradeRoute's policy table —
// same escalation Lab 13's TestDecideRoute uses: sufficient always
// proceeds, retry loops only within budget, anything unrecognized degrades
// unconditionally regardless of budget.
func TestDecideGradeRoute(t *testing.T) {
	tests := []struct {
		name    string
		verdict string
		iter    int
		maxIter int
		want    string
	}{
		{"sufficient no primeiro passe", VerdictSufficient, 0, maxIterations, RouteGradeSufficient},
		{"sufficient mesmo com orçamento já esgotado", VerdictSufficient, maxIterations, maxIterations, RouteGradeSufficient},
		{"sufficient mesmo acima do orçamento", VerdictSufficient, maxIterations + 5, maxIterations, RouteGradeSufficient},
		{"retry com orçamento disponível", VerdictRetry, 0, maxIterations, RouteGradeRetry},
		{"retry na última iteração ainda dentro do orçamento", VerdictRetry, maxIterations - 1, maxIterations, RouteGradeRetry},
		{"retry exatamente no limite (iter == maxIter) degrada", VerdictRetry, maxIterations, maxIterations, RouteGradeDegraded},
		{"retry acima do limite degrada", VerdictRetry, maxIterations + 1, maxIterations, RouteGradeDegraded},
		{"orçamento zero: primeira insuficiência já degrada", VerdictRetry, 0, 0, RouteGradeDegraded},
		{"verdict vazio degrada mesmo com orçamento cheio", "", 0, maxIterations, RouteGradeDegraded},
		{"verdict com lixo degrada mesmo com orçamento cheio", "not-a-real-verdict", 0, maxIterations, RouteGradeDegraded},
		{"verdict com capitalização errada degrada (case-sensitive)", "Sufficient", 0, maxIterations, RouteGradeDegraded},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := decideGradeRoute(tc.verdict, tc.iter, tc.maxIter); got != tc.want {
				t.Errorf("decideGradeRoute(%q, %d, %d) = %q, want %q", tc.verdict, tc.iter, tc.maxIter, got, tc.want)
			}
		})
	}
}

func TestParseGraderOutput(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want GraderOutput
	}{
		{
			name: "map completo (forma real de AgentNode com OutputSchema)",
			in: map[string]any{
				"verdict": "sufficient", "reasoning": "evidence matches",
				"action": "restart_service", "service": "checkout-api", "environment": "staging",
			},
			want: GraderOutput{Verdict: "sufficient", Reasoning: "evidence matches", Action: "restart_service", Service: "checkout-api", Environment: "staging"},
		},
		{
			name: "map só com verdict/reasoning (retry não propõe ação)",
			in:   map[string]any{"verdict": "retry", "reasoning": "not enough"},
			want: GraderOutput{Verdict: "retry", Reasoning: "not enough"},
		},
		{
			name: "string JSON (fallback defensivo)",
			in:   `{"verdict":"sufficient","reasoning":"ok","action":"none","service":"x","environment":"staging"}`,
			want: GraderOutput{Verdict: "sufficient", Reasoning: "ok", Action: "none", Service: "x", Environment: "staging"},
		},
		{
			name: "string malformada vira Grade zero (degrada via decideGradeRoute)",
			in:   "not json",
			want: GraderOutput{},
		},
		{
			name: "nil vira Grade zero",
			in:   nil,
			want: GraderOutput{},
		},
		{
			name: "tipo inesperado vira Grade zero",
			in:   42,
			want: GraderOutput{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseGraderOutput(tc.in); got != tc.want {
				t.Errorf("parseGraderOutput(%#v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestNextTopK(t *testing.T) {
	tests := []struct {
		iteration int
		want      int
	}{
		{0, defaultTopK},
		{1, defaultTopK + retryTopKStep},
		{2, defaultTopK + 2*retryTopKStep},
		{100, maxTopK}, // clamped
	}
	for _, tc := range tests {
		if got := nextTopK(tc.iteration); got != tc.want {
			t.Errorf("nextTopK(%d) = %d, want %d", tc.iteration, got, tc.want)
		}
	}
}
