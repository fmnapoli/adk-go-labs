package main

import "testing"

// TestDecideRoute é a tabela central deste lab: decideRoute é a política de
// roteamento inteira do loop corrective-RAG, incluindo o corte por
// iteração — é o que garante que um grader ruim (ou um grafo mal ligado)
// nunca vira um loop sem fim. Nenhum subteste toca rede ou LLM: Grade é um
// valor Go puro, construído à mão.
func TestDecideRoute(t *testing.T) {
	tests := []struct {
		name    string
		grade   Grade
		iter    int
		maxIter int
		want    string
	}{
		// --- grade suficiente: sempre responde, mesmo com o orçamento
		// zerado — um grade bom não deveria ser descartado só porque o
		// loop já rodou muitas vezes antes de chegar nele.
		{
			name:    "sufficient no primeiro passe",
			grade:   Grade{Verdict: VerdictSufficient},
			iter:    0,
			maxIter: 2,
			want:    RouteAnswer,
		},
		{
			name:    "sufficient mesmo com orçamento já esgotado",
			grade:   Grade{Verdict: VerdictSufficient},
			iter:    2,
			maxIter: 2,
			want:    RouteAnswer,
		},

		// --- insuficiente, orçamento disponível: o veredito do grader
		// (retry vs rewrite) decide o próximo nó.
		{
			name:    "retry com orçamento disponível",
			grade:   Grade{Verdict: VerdictRetry},
			iter:    0,
			maxIter: 2,
			want:    RouteRetry,
		},
		{
			name:    "retry na última iteração ainda dentro do orçamento",
			grade:   Grade{Verdict: VerdictRetry},
			iter:    1,
			maxIter: 2,
			want:    RouteRetry,
		},
		{
			name:    "rewrite com orçamento disponível",
			grade:   Grade{Verdict: VerdictRewrite},
			iter:    0,
			maxIter: 2,
			want:    RouteRewrite,
		},
		{
			name:    "rewrite na última iteração ainda dentro do orçamento",
			grade:   Grade{Verdict: VerdictRewrite},
			iter:    1,
			maxIter: 2,
			want:    RouteRewrite,
		},

		// --- insuficiente, orçamento esgotado: degrada, não importa qual
		// das duas rotas de correção o grader pediu. iter == maxIter é a
		// borda exata (o N-ésimo grade já rodou; não há mais tentativa).
		{
			name:    "retry exatamente no limite (iter == maxIter) degrada",
			grade:   Grade{Verdict: VerdictRetry},
			iter:    2,
			maxIter: 2,
			want:    RouteAnswerDegraded,
		},
		{
			name:    "rewrite exatamente no limite (iter == maxIter) degrada",
			grade:   Grade{Verdict: VerdictRewrite},
			iter:    2,
			maxIter: 2,
			want:    RouteAnswerDegraded,
		},
		{
			name:    "retry acima do limite degrada (defensivo, iter nunca deveria passar de maxIter)",
			grade:   Grade{Verdict: VerdictRetry},
			iter:    5,
			maxIter: 2,
			want:    RouteAnswerDegraded,
		},
		{
			name:    "orçamento zero: primeira insuficiência já degrada",
			grade:   Grade{Verdict: VerdictRetry},
			iter:    0,
			maxIter: 0,
			want:    RouteAnswerDegraded,
		},

		// --- grade malformado ou ausente: NUNCA pode resultar numa rota
		// de loop (retry/rewrite), mesmo com orçamento de sobra — essa é
		// a garantia central do exercício quebrado de propósito (README):
		// um grader que responde algo fora do schema não pode, por si só,
		// manter o loop rodando.
		{
			name:    "verdict vazio degrada mesmo com orçamento cheio",
			grade:   Grade{Verdict: ""},
			iter:    0,
			maxIter: 5,
			want:    RouteAnswerDegraded,
		},
		{
			name:    "verdict com lixo degrada mesmo com orçamento cheio",
			grade:   Grade{Verdict: "maybe"},
			iter:    0,
			maxIter: 5,
			want:    RouteAnswerDegraded,
		},
		{
			name:    "verdict com capitalização errada degrada (comparação é estrita)",
			grade:   Grade{Verdict: "SUFFICIENT"},
			iter:    0,
			maxIter: 5,
			want:    RouteAnswerDegraded,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := decideRoute(tc.grade, tc.iter, tc.maxIter)
			if got != tc.want {
				t.Errorf("decideRoute(%+v, iter=%d, maxIter=%d) = %q, want %q",
					tc.grade, tc.iter, tc.maxIter, got, tc.want)
			}
		})
	}
}

// TestParseGradeOutput cobre o parsing da saída do agente grader
// (OutputSchema restrito a {verdict, reasoning}). ev.Output chega como
// map[string]any (ver o comentário de parseGradeOutput) — o branch string é
// um fallback defensivo, do mesmo jeito que parseClassifierOutput no Lab 08
// (labs/08-routing/main.go).
func TestParseGradeOutput(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want Grade
	}{
		{
			name: "map[string]any bem formado (o caminho real, ver Lab 08)",
			in:   map[string]any{"verdict": "sufficient", "reasoning": "cita a seção certa"},
			want: Grade{Verdict: "sufficient", Reasoning: "cita a seção certa"},
		},
		{
			name: "map[string]any com verdict desconhecido passa adiante como está (decideRoute é quem rejeita)",
			in:   map[string]any{"verdict": "maybe", "reasoning": "??"},
			want: Grade{Verdict: "maybe", Reasoning: "??"},
		},
		{
			name: "map[string]any sem a chave verdict",
			in:   map[string]any{"reasoning": "sem veredito"},
			want: Grade{Verdict: "", Reasoning: "sem veredito"},
		},
		{
			name: "JSON como string (fallback defensivo)",
			in:   `{"verdict":"retry","reasoning":"faltou evidência"}`,
			want: Grade{Verdict: "retry", Reasoning: "faltou evidência"},
		},
		{
			name: "string que não é JSON",
			in:   "not json at all",
			want: Grade{},
		},
		{
			name: "nil",
			in:   nil,
			want: Grade{},
		},
		{
			name: "tipo totalmente inesperado",
			in:   42,
			want: Grade{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseGradeOutput(tc.in)
			if got != tc.want {
				t.Errorf("parseGradeOutput(%#v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}
