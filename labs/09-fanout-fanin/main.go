// Lab 09 — Fan-out / fan-in (Módulo 4): paralelismo com barreira.
//
// Lab 08 encerrou com um grafo que bifurca (Start → classify → {page,
// ticket, ignore, review}): de um nó, várias arestas de saída, mas só UMA
// delas dispara por execução — StringRoute decide qual. Este lab introduz a
// outra forma de "um nó, várias arestas": fan-out de verdade, onde TODAS as
// arestas de saída disparam na mesma execução, em paralelo. O grafo:
//
//	Start → dispatch ─┬─> metrics      ──┐
//	                   ├─> deploys      ──┼─> join → consolidate
//	                   └─> dependencies ──┘
//
// dispatch valida o nome de um serviço; os três investigadores (metrics,
// deploys, dependencies — investigators.go) rodam concorrentemente, cada um
// uma função pura sobre seu próprio fixture, sem ver o que os outros dois
// concluíram. join é um workflow.NewJoinNode: a barreira que esse fan-out
// exige — ele só ativa DEPOIS que os três investigadores terminaram, e
// entrega ao consolidate um único map[string]any, chaveado pelo NOME do nó
// predecessor (join_node.go:30, verificado lendo o arquivo inteiro antes de
// escrever este lab). Como este lab nomeia cada investigador exatamente
// igual ao seu Finding.Investigator (investigators.go), o mapa que o join
// entrega já vem indexado por essas mesmas três strings — não existe uma
// tabela de tradução "nome do nó" → "nome do investigador" em lugar
// nenhum, os dois são o mesmo valor por construção.
//
// # Fan-out não é paralelismo grátis
//
// A primeira suposição razoável sobre "sem join" é que os três
// investigadores convergindo direto no consolidate fariam consolidate
// rodar três vezes, uma por predecessor concluído. Rodando de verdade
// (Exercício 2, solucao/exercicio-2-sem-join/main.go) essa suposição está
// ERRADA: o motor nem chega a executar o grafo. workflow.New valida o
// fan-in na construção (validateFanIn, workflow/validation.go:369-386) e
// rejeita qualquer nó que não seja *JoinNode com duas ou mais arestas de
// entrada incondicionais — exatamente o padrão de "três investigadores
// apontando pro mesmo consolidate sem barreira". O erro real, capturado
// rodando o exercício:
//
//	non-JoinNode fan-in is not yet supported: node "consolidate" has 3
//	unconditional incoming edges; use a JoinNode to converge branches
//
// (workflow.ErrUnsupportedFanIn, validation.go:61-65). Ou seja: "fan-out
// não é paralelismo grátis" aqui não é só uma armadilha de runtime — o
// motor SABE que esse padrão não tem uma semântica seguramente definida
// ("which the scheduler does not yet serialize safely", mesmo comentário)
// e recusa construir o grafo, em vez de deixar consolidate rodar
// múltiplas vezes silenciosamente. join_node.go:27-31 é explícito sobre o
// contrato do lado que FUNCIONA: um JoinNode "is activated exactly once,
// after every predecessor declared by the graph edges has completed" — a
// barreira não é um detalhe de implementação, é a única peça que o motor
// aceita para fazer "rode em paralelo" e "junte o resultado uma vez só"
// serem compatíveis.
//
// # WithMaxConcurrency: alcançável, mas não via workflowagent.Config
//
// workflow.WithMaxConcurrency(n) (workflow.go:198) é um workflow.Option,
// consumido só por workflow.New(name, edges, opts...) (workflow.go:230).
// agent/workflowagent.Config (workflowagent.go:32-39) não tem campo nenhum
// para opções — Config.Edges vira workflow.New(cfg.Name, cfg.Edges) sem
// variádicos (workflow.go do pacote workflowagent:48), então
// workflowagent.New literalmente não tem como repassar WithMaxConcurrency.
// Isso não é um buraco na API: workflow.Workflow.Run tem a assinatura
// `func(agent.InvocationContext) iter.Seq2[*session.Event, error]`
// (workflow.go:281) — exatamente a mesma forma do campo
// agent.Config.Run (agent.go:99) — então dá pra construir o workflow à
// mão e passar o método Run dele direto como a lógica de um agent.New
// comum, sem workflowagent no meio. É o mesmo padrão que
// internal/configurable/configurable_workflow.go:101-112 usa (código real
// do próprio ADK, não uma invenção deste lab) para expor max_concurrency
// no YAML de workflow. buildFanOutFanIn abaixo faz exatamente isso.
//
//	go run ./labs/09-fanout-fanin console
//	ADK_LAB_MAXCONCURRENCY=1 go run ./labs/09-fanout-fanin console
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/workflow"
)

// buildFanOutFanIn assembles the graph and wraps it in a plain agent.Agent
// via agent.New — not workflowagent.New — precisely so maxConcurrency (a
// workflow.Option) can reach workflow.New. See the package comment above
// for why workflowagent.Config cannot carry it.
func buildFanOutFanIn(maxConcurrency int) (agent.Agent, error) {
	dispatchNode := workflow.NewFunctionNode("dispatch", func(_ agent.Context, raw string) (string, error) {
		return parseService(raw)
	}, workflow.NodeConfig{})

	metricsNode := workflow.NewFunctionNode(investigatorMetrics, func(_ agent.Context, service string) (Finding, error) {
		return investigateMetrics(service), nil
	}, workflow.NodeConfig{})
	deploysNode := workflow.NewFunctionNode(investigatorDeploys, func(_ agent.Context, service string) (Finding, error) {
		return investigateDeploys(service), nil
	}, workflow.NodeConfig{})
	dependenciesNode := workflow.NewFunctionNode(investigatorDependencies, func(_ agent.Context, service string) (Finding, error) {
		return investigateDependencies(service), nil
	}, workflow.NodeConfig{})

	// The barrier: activates once, after metrics, deploys AND dependencies
	// have all completed. See the package comment and README Teoria.
	joinNode := workflow.NewJoinNode("join")

	consolidateNode := workflow.NewFunctionNode("consolidate", func(_ agent.Context, gathered map[string]any) (string, error) {
		return consolidate(gathered)
	}, workflow.NodeConfig{})

	eb := workflow.NewEdgeBuilder()
	eb.Add(workflow.Start, dispatchNode)
	eb.AddFanOut(dispatchNode, metricsNode, deploysNode, dependenciesNode)
	eb.AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode)
	eb.Add(joinNode, consolidateNode)

	w, err := workflow.New("fanout_fanin_investigation", eb.Build(), workflow.WithMaxConcurrency(maxConcurrency))
	if err != nil {
		return nil, fmt.Errorf("building workflow: %w", err)
	}

	// agent.New + w.Run is the reachable path for WithMaxConcurrency — see
	// the package comment. w.Run already has the exact signature
	// agent.Config.Run wants, so no adapter closure is needed.
	return agent.New(agent.Config{
		Name: "fanout_fanin_investigation",
		Description: "Fans out to three independent investigators (metrics, deploys, dependencies), " +
			"joins on all three, and consolidates their findings into one deterministic report.",
		Run: w.Run,
	})
}

// consolidate is the FunctionNode body behind the "consolidate" node: it
// unpacks the JoinNode's aggregated map[string]any into a []Finding and
// hands it to merge (investigators.go), which is the piece actually
// responsible for order-independence. Ranging gathered (Go map iteration
// order is randomized per spec, not just "arbitrary once") means the slice
// merge receives is built in a genuinely different order run to run — this
// is what investigators_test.go's TestMerge_DeterministicRegardlessOfOrder
// exists to guard against, not a hypothetical.
func consolidate(gathered map[string]any) (string, error) {
	if len(gathered) != 3 {
		return "", fmt.Errorf("consolidate: expected 3 findings from the join barrier, got %d", len(gathered))
	}
	findings := make([]Finding, 0, len(gathered))
	for name, v := range gathered {
		f, ok := v.(Finding)
		if !ok {
			return "", fmt.Errorf("consolidate: investigator %q produced %T, want Finding", name, v)
		}
		findings = append(findings, f)
	}
	return renderReport(merge(findings)), nil
}

func main() {
	ctx := context.Background()

	maxConcurrency := 0 // 0 = unlimited, workflow.go:152
	if raw := os.Getenv("ADK_LAB_MAXCONCURRENCY"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			log.Fatalf("ADK_LAB_MAXCONCURRENCY=%q is not an integer: %v", raw, err)
		}
		maxConcurrency = n
	}

	root, err := buildFanOutFanIn(maxConcurrency)
	if err != nil {
		log.Fatalf("failed to build fan-out/fan-in workflow: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
