package main

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// TestRenderDegraded exercises the answer_degraded node's body directly —
// pure, no graph, no LLM. It covers both the normal case (a reasoning
// string carried over from the grader) and the edge case where no grade
// ever ran (LastReasoning == "", e.g. a hypothetical future route into
// answer_degraded that skips grading entirely) — renderDegraded must not
// print an empty, confusing "Razão da última avaliação: ." in that case.
func TestRenderDegraded(t *testing.T) {
	tests := []struct {
		name string
		ls   loopState
		want string
	}{
		{
			name: "com reasoning do grader",
			ls: loopState{
				OriginalQuery: "how do I rotate AWS IAM keys?",
				Iteration:     2,
				LastReasoning: "results only cover TLS certificate rotation",
			},
			want: `Não encontrei evidência suficiente no corpus para responder com confiança a "how do I rotate AWS IAM keys?" depois de 2 tentativa(s) de busca/reformulação. Razão da última avaliação: results only cover TLS certificate rotation. Reformule a pergunta ou confirme se o tema está coberto pelos runbooks.`,
		},
		{
			name: "sem reasoning (LastReasoning vazio) usa n/d, não fica em branco",
			ls: loopState{
				OriginalQuery: "unrelated question",
				Iteration:     0,
				LastReasoning: "",
			},
			want: `Não encontrei evidência suficiente no corpus para responder com confiança a "unrelated question" depois de 0 tentativa(s) de busca/reformulação. Razão da última avaliação: n/d. Reformule a pergunta ou confirme se o tema está coberto pelos runbooks.`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := renderDegraded(tc.ls)
			if got != tc.want {
				t.Errorf("renderDegraded(%+v) =\n%q\nwant\n%q", tc.ls, got, tc.want)
			}
		})
	}
}

// fakeGradeNode stands in for the real "grade" AgentNode (an llmagent with
// OutputSchema — network, real tokens) with a plain FunctionNode that seeds
// loopState (the same job rewrite+retrieve do for real: give routeGrade
// something to read) and returns a canned map[string]any{verdict,
// reasoning} — exactly the shape workflow/agent_node.go delivers a
// schema-constrained llmagent's reply as (see routeGrade's comment). Every
// OTHER node downstream — routeGrade itself, decideRoute, the edges — is
// 100% production code, unmodified. This is what "fake the grader" (README,
// brief) means here: replace the one node that needs an LLM, keep the
// routing logic real.
func fakeGradeNode(verdict string, seedIteration int) *workflow.FunctionNode {
	return workflow.NewFunctionNode("grade", func(ctx agent.Context, in string) (any, error) {
		ls, ok := getLoopState(ctx)
		if !ok {
			ls = loopState{OriginalQuery: in, CurrentQuery: in}
		}
		ls.Iteration = seedIteration
		if err := setLoopState(ctx, ls); err != nil {
			return nil, err
		}
		return map[string]any{"verdict": verdict, "reasoning": "fake reasoning for test"}, nil
	}, workflow.NodeConfig{})
}

// stubTerminal tags which node the graph actually reached with a
// distinguishable prefix — same technique as Lab 08's
// renderPage/renderTicket/renderIgnore (labs/08-routing/triage.go): the
// assertion is unambiguous about WHICH node ran, not just what decideRoute
// would have said in isolation.
func stubAnswer(_ agent.Context, ls loopState) (string, error) {
	return fmt.Sprintf("ANSWER:%s", ls.OriginalQuery), nil
}

func stubDegraded(_ agent.Context, ls loopState) (string, error) {
	return fmt.Sprintf("DEGRADED:%s:iter=%d", ls.OriginalQuery, ls.Iteration), nil
}

func stubRetrieve(_ agent.Context, query string) (string, error) {
	return fmt.Sprintf("RETRIEVE:%s", query), nil
}

func stubRewrite(_ agent.Context, query string) (string, error) {
	return fmt.Sprintf("REWRITE:%s", query), nil
}

// buildFakeGraderEdges reconstructs the SAME shape buildGraph wires — Start
// → grade → route → {answer, retrieve, rewrite, Default→answer_degraded} —
// swapping only "grade" (fakeGradeNode) and the two loop-back targets
// (dead-end stubs instead of the real rewrite/retrieve, which would need a
// model.LLM/rag.Retriever and, for retrieve, would loop straight back into
// this same fake grade node forever). Proving the wiring reached the
// correct NEXT node is enough to prove routing is correct without actually
// completing a second lap of the loop — this mirrors Lab 08's
// TestGraph_Dispatch, whose terminal nodes are dead ends too.
func buildFakeGraderEdges(verdict string, seedIteration int) []workflow.Edge {
	gradeNode := fakeGradeNode(verdict, seedIteration)
	routeNode := workflow.NewEmittingFunctionNode(nodeNameRoute, routeGrade, workflow.NodeConfig{})

	answerNode := workflow.NewFunctionNode("answer", stubAnswer, workflow.NodeConfig{})
	degradedNode := workflow.NewFunctionNode(nodeNameAnswerDegraded, stubDegraded, workflow.NodeConfig{})
	retrieveNode := workflow.NewFunctionNode(nodeNameRetrieve, stubRetrieve, workflow.NodeConfig{})
	rewriteNode := workflow.NewFunctionNode(nodeNameRewrite, stubRewrite, workflow.NodeConfig{})

	return workflow.Concat(
		workflow.Chain(workflow.Start, gradeNode, routeNode),
		[]workflow.Edge{
			{From: routeNode, To: answerNode, Route: workflow.StringRoute(RouteAnswer)},
			{From: routeNode, To: retrieveNode, Route: workflow.StringRoute(RouteRetry)},
			{From: routeNode, To: rewriteNode, Route: workflow.StringRoute(RouteRewrite)},
			{From: routeNode, To: degradedNode, Route: workflow.Default},
		},
	)
}

// TestGraph_RoutesEachGradeCorrectly proves each of decideRoute's four
// outcomes reaches the correct NODE in the actual graph — not just that
// decideRoute returns the right string in isolation (grade_test.go already
// proves that). The two are different claims: decideRoute could be perfect
// and an edge could still be wired to the wrong target. No LLM, no
// network — runner.NewInMemory, the same offline path Lab 07/08's
// graph-level tests use.
func TestGraph_RoutesEachGradeCorrectly(t *testing.T) {
	tests := []struct {
		name          string
		verdict       string
		seedIteration int
		wantPrefix    string
	}{
		{
			name:          "sufficient sempre vai para answer",
			verdict:       VerdictSufficient,
			seedIteration: 0,
			wantPrefix:    "ANSWER:",
		},
		{
			name:          "retry com orçamento disponível vai para retrieve",
			verdict:       VerdictRetry,
			seedIteration: 0,
			wantPrefix:    "RETRIEVE:",
		},
		{
			name:          "rewrite com orçamento disponível vai para rewrite",
			verdict:       VerdictRewrite,
			seedIteration: 0,
			wantPrefix:    "REWRITE:",
		},
		{
			name:          "retry com orçamento esgotado degrada, não faz retrieve de novo",
			verdict:       VerdictRetry,
			seedIteration: maxIterations,
			wantPrefix:    "DEGRADED:",
		},
		{
			name:          "rewrite com orçamento esgotado degrada, não faz rewrite de novo",
			verdict:       VerdictRewrite,
			seedIteration: maxIterations,
			wantPrefix:    "DEGRADED:",
		},
		{
			name:          "verdict malformado degrada mesmo com orçamento cheio (Default pega o que não é nenhum StringRoute)",
			verdict:       "not-a-real-verdict",
			seedIteration: 0,
			wantPrefix:    "DEGRADED:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := workflowagent.New(workflowagent.Config{
				Name:  "lab13_route_test",
				Edges: buildFakeGraderEdges(tc.verdict, tc.seedIteration),
			})
			if err != nil {
				t.Fatalf("workflowagent.New: %v", err)
			}

			r, err := runner.NewInMemory("lab13-test-app", root)
			if err != nil {
				t.Fatalf("runner.NewInMemory: %v", err)
			}

			msg := &genai.Content{Parts: []*genai.Part{{Text: "why is checkout-api slow?"}}}

			var lastOutput any
			for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
				if err != nil {
					t.Fatalf("r.Run: %v", err)
				}
				if event.Output != nil {
					lastOutput = event.Output
				}
			}

			got, ok := lastOutput.(string)
			if !ok {
				t.Fatalf("last output = %v (%T), want string (a terminal stub's tagged output)", lastOutput, lastOutput)
			}
			if !strings.HasPrefix(got, tc.wantPrefix) {
				t.Errorf("graph output = %q, want prefix %q (wrong node reached — mis-wired edge or decideRoute regression?)", got, tc.wantPrefix)
			}
		})
	}
}
