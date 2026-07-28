// exercicio-4-loop-sem-limite — Exercício 4 do Lab 13 (quebrado de
// propósito): o grader em loop SEM limite de iterações.
//
// Duplica rewrite/retrieve/grade/route de ../../main.go (mesma convenção de
// duplicação intencional dos Labs 07-12: cada solução roda standalone) com
// UMA mudança cirúrgica: decideRouteUnbounded, abaixo, é decideRoute
// (../../grade.go) SEM os parâmetros iter/maxIter — ela não tem CAPACIDADE
// de saber quantas vezes o loop já rodou, porque ninguém contou. Verdict
// "retry" sempre devolve RouteRetry; "rewrite" sempre devolve RouteRewrite.
// Só um grade malformado ainda degrada — essa proteção não é o que este
// exercício quebra; o que falta aqui é SÓ o corte por orçamento.
//
// A pergunta abaixo (askAboutSomethingNotInCorpus) é sobre um assunto que
// não existe em nenhum dos 6 arquivos de labs/05-rag-fundamentos/corpus —
// o grader real (LLM) não tem como um dia responder "sufficient" a ela.
// Rodar isto sem nenhum limite externo chamaria a API do modelo
// (grade, e às vezes rewrite) indefinidamente. Este programa NÃO impõe
// nenhum limite interno — de propósito, é o ponto do exercício — então
// quem chama precisa impor um de FORA:
//
//	timeout 90s go run ./labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite
//
// O resultado real dessa execução (quantas iterações rodaram antes do
// `timeout` matar o processo, e a confirmação de que NADA dentro do
// programa jamais teria parado sozinho) está registrado no relatório
// m5-task-3-report.md e citado no README do lab (Exercícios).
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// Reused verbatim from ../../main.go's constants (collection/embedding
// already ingested by `go run ./labs/13-rag-agentico-grafo ingest`; this
// exercise does not re-ingest) and from ../../grade.go's route/verdict
// values.
const (
	collectionName               = "adk_labs_13_graph"
	embeddingDims                = 768
	fixedTopK                    = 3 // sem escalonamento por iteração aqui — ao contrário de ../../main.go, propositalmente: este exercício já é sobre UM orçamento faltando, não precisa de dois.
	verdictSufficient            = "sufficient"
	verdictRetry                 = "retry"
	verdictRewrite               = "rewrite"
	routeAnswer                  = "answer"
	routeRetry                   = "retry"
	routeRewrite                 = "rewrite"
	routeAnswerDegraded          = "answer_degraded"
	askAboutSomethingNotInCorpus = "how do I rotate AWS IAM access keys used by the deploy pipeline?"
)

// grade mirrors ../../grade.go's Grade — duplicated, not imported (this is
// a separate `package main`, and every solucao/ program in this repo
// duplicates rather than importing across main packages).
type grade struct {
	Verdict   string
	Reasoning string
}

// decideRouteUnbounded is decideRoute (../../grade.go) with the budget
// check surgically removed — it takes ONLY the grade, nothing that could
// tell it "how many times has this already happened". A "retry" or
// "rewrite" verdict ALWAYS returns to the matching route, forever. Only a
// grade this function does not recognize at all (empty, garbage, a schema
// violation) still degrades — see the file header for why that one
// safeguard is intentionally left in place.
func decideRouteUnbounded(g grade) string {
	switch g.Verdict {
	case verdictSufficient:
		return routeAnswer
	case verdictRetry:
		return routeRetry
	case verdictRewrite:
		return routeRewrite
	default:
		return routeAnswerDegraded
	}
}

func parseGrade(in any) grade {
	m, ok := in.(map[string]any)
	if !ok {
		return grade{}
	}
	verdict, _ := m["verdict"].(string)
	reasoning, _ := m["reasoning"].(string)
	return grade{Verdict: verdict, Reasoning: reasoning}
}

type loopState struct {
	OriginalQuery string
	CurrentQuery  string
	Iteration     int // só para o log.Printf abaixo — NUNCA lido por decideRouteUnbounded.
	LastReasoning string
}

func loopStateKey(ctx agent.Context) string { return "ex4_loop:" + ctx.InvocationID() }

func getLoopState(ctx agent.Context) (loopState, bool) {
	v, err := ctx.Session().State().Get(loopStateKey(ctx))
	if err != nil {
		return loopState{}, false
	}
	ls, ok := v.(loopState)
	return ls, ok
}

func setLoopState(ctx agent.Context, ls loopState) error {
	return ctx.Session().State().Set(loopStateKey(ctx), ls)
}

func rewriteQuery(m model.LLM) func(agent.Context, string) (string, error) {
	return func(ctx agent.Context, input string) (string, error) {
		ls, ok := getLoopState(ctx)
		if !ok {
			ls = loopState{OriginalQuery: input, CurrentQuery: input}
			return input, setLoopState(ctx, ls)
		}
		req := &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText(
			fmt.Sprintf("Rewrite this failed search query with different wording. Original: %s\nWhy it failed: %s\nRespond with ONLY the rewritten query.",
				ls.OriginalQuery, ls.LastReasoning), genai.RoleUser)}}
		var text string
		for out, err := range m.GenerateContent(ctx, req, false) {
			if err != nil {
				return "", err
			}
			if out.Content != nil {
				for _, p := range out.Content.Parts {
					if p.Text != "" {
						text = strings.TrimSpace(p.Text)
					}
				}
			}
			break
		}
		if text == "" {
			text = ls.OriginalQuery
		}
		ls.CurrentQuery = text
		return text, setLoopState(ctx, ls)
	}
}

func retrieveChunks(retriever rag.Retriever) func(agent.Context, string) (map[string]any, error) {
	return func(ctx agent.Context, query string) (map[string]any, error) {
		results, err := retriever.Retrieve(ctx, query, fixedTopK)
		if err != nil {
			return nil, err
		}
		ls, _ := getLoopState(ctx)
		ls.CurrentQuery = query
		if err := setLoopState(ctx, ls); err != nil {
			return nil, err
		}
		return map[string]any{"query": query, "results": results}, nil
	}
}

// routeGradeUnbounded is ../../main.go's routeGrade with decideRoute
// replaced by decideRouteUnbounded, and log.Printf added so a partial run
// (killed from outside — see the file header) still shows exactly how many
// grade calls happened before that.
func routeGradeUnbounded(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
	g := parseGrade(in)
	ls, _ := getLoopState(ctx)
	ls.Iteration++ // só para observabilidade — decideRouteUnbounded nunca vê este valor.
	ls.LastReasoning = g.Reasoning

	route := decideRouteUnbounded(g)
	log.Printf("iteration %d: verdict=%q reasoning=%q -> route=%q", ls.Iteration, g.Verdict, g.Reasoning, route)

	if err := setLoopState(ctx, ls); err != nil {
		return nil, err
	}

	var payload any
	switch route {
	case routeRetry:
		payload = ls.CurrentQuery
	case routeRewrite:
		payload = ls.OriginalQuery
	default:
		payload = ls
	}

	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route}
	ev.Output = payload
	return nil, emit(ev)
}

const graderInstruction = `You are a strict evidence grader for an SRE runbook corpus. You receive JSON
{"query","results"}. Reply "sufficient" only if the results directly and
specifically answer the query. Otherwise reply "retry" (same query, more
results might help) or "rewrite" (the query itself needs different
wording). Always include a one-sentence "reasoning". Respond ONLY via the
required JSON schema.`

func graderSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"verdict":   {Type: genai.TypeString, Enum: []string{verdictSufficient, verdictRetry, verdictRewrite}},
			"reasoning": {Type: genai.TypeString},
		},
		Required: []string{"verdict", "reasoning"},
	}
}

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}
	m := labkit.MustModel(ctx)

	embedder, err := rag.NewGeminiEmbedder(ctx, rag.DefaultEmbeddingModel, embeddingDims)
	if err != nil {
		log.Fatalf("build embedder: %v", err)
	}
	store, err := rag.NewQdrantStore(ctx, rag.QdrantConfig{Addr: "localhost:6334", Collection: collectionName}, embedder)
	if err != nil {
		log.Fatalf("build qdrant store: %v", err)
	}
	if err := store.EnsureCollection(ctx); err != nil {
		log.Fatalf("qdrant não respondeu (rode `make infra-up` e `go run ./labs/13-rag-agentico-grafo ingest`): %v", err)
	}

	rewriteNode := workflow.NewFunctionNode("rewrite", rewriteQuery(m), workflow.NodeConfig{})
	retrieveNode := workflow.NewFunctionNode("retrieve", retrieveChunks(store), workflow.NodeConfig{})

	graderAgent, err := llmagent.New(llmagent.Config{
		Name: "grade", Model: m, Description: "grades evidence",
		Instruction: graderInstruction, OutputSchema: graderSchema(),
	})
	if err != nil {
		log.Fatalf("create grader agent: %v", err)
	}
	gradeNode, err := workflow.NewAgentNode(graderAgent, workflow.NodeConfig{})
	if err != nil {
		log.Fatalf("create grade node: %v", err)
	}

	routeNode := workflow.NewEmittingFunctionNode("route", routeGradeUnbounded, workflow.NodeConfig{})

	answerNode := workflow.NewEmittingFunctionNode("answer",
		func(_ agent.Context, ls loopState, _ func(*session.Event) error) (string, error) {
			return fmt.Sprintf("ANSWER after %d iteration(s): %s", ls.Iteration, ls.OriginalQuery), nil
		}, workflow.NodeConfig{})
	degradedNode := workflow.NewEmittingFunctionNode("answer_degraded",
		func(_ agent.Context, ls loopState, _ func(*session.Event) error) (string, error) {
			return fmt.Sprintf("DEGRADED (malformed grade) after %d iteration(s): %s", ls.Iteration, ls.OriginalQuery), nil
		}, workflow.NodeConfig{})

	edges := workflow.Concat(
		workflow.Chain(workflow.Start, rewriteNode, retrieveNode, gradeNode, routeNode),
		[]workflow.Edge{
			{From: routeNode, To: answerNode, Route: workflow.StringRoute(routeAnswer)},
			{From: routeNode, To: retrieveNode, Route: workflow.StringRoute(routeRetry)},
			{From: routeNode, To: rewriteNode, Route: workflow.StringRoute(routeRewrite)},
			{From: routeNode, To: degradedNode, Route: workflow.Default},
		},
	)

	root, err := workflowagent.New(workflowagent.Config{
		Name:      "exercicio4_loop_sem_limite",
		Edges:     edges,
		SubAgents: []agent.Agent{graderAgent},
	})
	if err != nil {
		log.Fatalf("workflowagent.New: %v", err)
	}

	r, err := runner.NewInMemory("lab13-ex4-app", root)
	if err != nil {
		log.Fatalf("runner.NewInMemory: %v", err)
	}

	log.Printf("pergunta (deliberadamente fora do corpus, ver o cabeçalho do arquivo): %q", askAboutSomethingNotInCorpus)
	log.Printf("SEM limite de iteração — quem para isto é o `timeout` externo que você usar pra rodar este binário, não este programa.")

	msg := &genai.Content{Parts: []*genai.Part{{Text: askAboutSomethingNotInCorpus}}}
	var lastOutput any
	for event, err := range r.Run(ctx, "user", "session", msg, agent.RunConfig{}) {
		if err != nil {
			log.Fatalf("r.Run: %v", err)
		}
		if event.Output != nil {
			lastOutput = event.Output
		}
	}
	log.Printf("terminou (sem timeout externo) com: %v", lastOutput)
}
