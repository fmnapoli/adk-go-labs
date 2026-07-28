// Exercício 2 do Lab 09 — de propósito quebrado.
//
// A pergunta do exercício: os três investigadores convergem direto no
// consolidate, sem workflow.NewJoinNode no meio. Quantas vezes o
// consolidate roda? Por quê?
//
// A resposta óbvia primeiro — "três vezes, uma por investigador que
// completa, cada vez com um único Finding" — é a suposição natural olhando
// só para workflow/scheduler.go:988-996 (appendSuccessor): um alvo que não
// é *JoinNode é agendado imediatamente a cada predecessor concluído, sem
// acumulação. Só que rodando este arquivo de verdade essa suposição está
// ERRADA, porque ela nunca chega a se tornar relevante: o motor recusa
// construir esse grafo.
//
// # O que acontece de verdade
//
// eb.Add(metricsNode, consolidateNode) + eb.Add(deploysNode,
// consolidateNode) + eb.Add(dependenciesNode, consolidateNode) — três
// arestas incondicionais (Route == nil) para o mesmo nó não-Join — é
// exatamente o padrão que workflow.New valida e rejeita ANTES de rodar
// qualquer coisa. validateFanIn (reference/adk-go/workflow/validation.go:
// 369-386) percorre todo nó que não é *JoinNode e, se ele tem mais de uma
// aresta de entrada incondicional, devolve workflow.ErrUnsupportedFanIn
// (validation.go:61-65) em vez de construir o grafo. Rodando este arquivo,
// a saída real é:
//
//	go run ./labs/09-fanout-fanin/solucao/exercicio-2-sem-join console
//
//	2026/07/28 01:40:11 workflowagent.New falhou: non-JoinNode fan-in is
//	not yet supported: node "consolidate" has 3 unconditional incoming
//	edges; use a JoinNode to converge branches
//	exit status 1
//
// Nenhum nó roda — nem dispatch, nem os três investigadores, nem
// consolidate. O processo termina com exit status 1 antes do launcher
// sequer existir; não há "Agent -> " nenhum no console. Esse é o
// comportamento CORRETO deste exercício: `go run` terminando com erro
// (não travando, não silenciando) é a evidência de que a validação
// funcionou, não um bug deste arquivo.
//
// # Por que o motor recusa em vez de só deixar rodar 3x
//
// O próprio comentário de ErrUnsupportedFanIn (validation.go:61-65) diz o
// porquê: um nó assim "would be activated once per predecessor, which the
// scheduler does not yet serialize safely" — não é uma escolha de design
// "3x é semanticamente errado, então bloqueamos"; é uma limitação real do
// scheduler hoje (misturaria outputs e cancel funcs entre ativações
// concorrentes do mesmo nome de nó). O motor prefere recusar a construção
// com um erro nomeado e acionável (`use a JoinNode to converge branches`)
// a deixar esse estado indefinido acontecer em produção. Contraste com o
// Exercício 2 do Lab 08 (solucao/exercicio-2-sem-default no lab de
// routing): lá, uma aresta faltando causa um dead-end SILENCIOSO em
// runtime, sem erro nenhum — o oposto exato deste caso, que é um erro
// ALTO e imediato em construção. Duas formas bem diferentes de "grafo mal
// desenhado", dois labs seguidos — vale comparar as duas.
//
// # Como consertar
//
// Substituir as três arestas por um workflow.NewJoinNode e
// AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode) —
// exatamente o que ../../main.go faz. joinNode.go:27-31 é o texto que
// diferencia os dois: um JoinNode "is activated exactly once, after every
// predecessor declared by the graph edges has completed" — é a única
// forma que o motor aceita para convergir mais de um predecessor
// incondicional no mesmo nó.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/workflow"
)

// Cópia mínima e independente de ../../investigators.go — cada solução
// deste lab roda standalone, duplicação é intencional (ver
// solucao/README.md).
const (
	investigatorMetrics      = "metrics"
	investigatorDeploys      = "deploys"
	investigatorDependencies = "dependencies"
)

type Finding struct {
	Investigator string
	Service      string
	Detail       string
}

func parseService(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("expected a service name, got empty input")
	}
	return s, nil
}

type serviceMetrics struct {
	Status       string
	Region       string
	ErrorRatePct float64
}

var metricsFixture = map[string]serviceMetrics{
	"checkout-api":    {Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2},
	"payments-worker": {Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01},
	"search-indexer":  {Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3},
	"auth-gateway":    {Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5},
}

func investigateMetrics(service string) Finding {
	m, ok := metricsFixture[service]
	if !ok {
		return Finding{Investigator: investigatorMetrics, Service: service, Detail: "unknown service — no metrics on record"}
	}
	return Finding{
		Investigator: investigatorMetrics, Service: service,
		Detail: fmt.Sprintf("%s, %.2f%% error rate (%s)", m.Status, m.ErrorRatePct, m.Region),
	}
}

type deployRecord struct {
	Version        string
	DeployedAt     string
	IncidentLinked bool
	Note           string
}

var deployFixture = map[string]deployRecord{
	"checkout-api": {
		Version: "v4.18.0", DeployedAt: "2026-05-04 09:14 UTC", IncidentLinked: true,
		Note: "nil promo.Rules dereference in pricing.Calculator.ApplyDiscount; rolled back to v4.17.3",
	},
	"auth-gateway": {
		Version: "v2.9.1", DeployedAt: "2026-02-20 10:00 UTC", IncidentLinked: false,
		Note: "no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy",
	},
	"payments-worker": {
		Version: "v1.4.2", DeployedAt: "2026-04-10 08:00 UTC", IncidentLinked: false,
		Note: "stable, no incident-linked deploy on record",
	},
	"search-indexer": {
		Version: "v3.0.5", DeployedAt: "2026-01-15 12:00 UTC", IncidentLinked: false,
		Note: "stable, no incident-linked deploy on record",
	},
}

func investigateDeploys(service string) Finding {
	d, ok := deployFixture[service]
	if !ok {
		return Finding{Investigator: investigatorDeploys, Service: service, Detail: "unknown service — no deploy history on record"}
	}
	incident := "not incident-linked"
	if d.IncidentLinked {
		incident = "INCIDENT-LINKED"
	}
	return Finding{
		Investigator: investigatorDeploys, Service: service,
		Detail: fmt.Sprintf("%s deployed %s (%s) — %s", d.Version, d.DeployedAt, incident, d.Note),
	}
}

var dependencyFixture = map[string][]string{
	"auth-gateway":    {"checkout-api", "payments-worker"},
	"checkout-api":    {},
	"payments-worker": {},
	"search-indexer":  {},
}

func investigateDependencies(service string) Finding {
	consumers, ok := dependencyFixture[service]
	if !ok {
		return Finding{Investigator: investigatorDependencies, Service: service, Detail: "unknown service — no dependency graph on record"}
	}
	if len(consumers) == 0 {
		return Finding{Investigator: investigatorDependencies, Service: service, Detail: "no known downstream consumers in this fixture"}
	}
	return Finding{
		Investigator: investigatorDependencies, Service: service,
		Detail: fmt.Sprintf("%d downstream consumer(s): %s", len(consumers), strings.Join(consumers, ", ")),
	}
}

func main() {
	ctx := context.Background()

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

	// This node body never runs — see the package comment. workflow.New
	// rejects the graph below before any node, including this one, ever
	// executes.
	consolidateNode := workflow.NewFunctionNode("consolidate", func(_ agent.Context, f Finding) (string, error) {
		return fmt.Sprintf("CONSOLIDATE RAN: investigator=%s detail=%s", f.Investigator, f.Detail), nil
	}, workflow.NodeConfig{})

	eb := workflow.NewEdgeBuilder()
	eb.Add(workflow.Start, dispatchNode)
	eb.AddFanOut(dispatchNode, metricsNode, deploysNode, dependenciesNode)
	// QUEBRADO DE PROPÓSITO: nenhum workflow.NewJoinNode entre os
	// investigadores e consolidate — três arestas incondicionais
	// convergindo no mesmo nó não-Join. Isso NÃO chega a rodar; ver o
	// comentário de pacote acima para o erro real que workflow.New
	// devolve.
	eb.Add(metricsNode, consolidateNode)
	eb.Add(deploysNode, consolidateNode)
	eb.Add(dependenciesNode, consolidateNode)

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "fanout_no_join",
		Description: "Exercício 2: fan-out sem JoinNode — três arestas incondicionais convergindo em consolidate.",
		Edges:       eb.Build(),
	})
	if err != nil {
		// Este log.Fatalf é o resultado esperado do exercício, não uma
		// falha deste arquivo — ver o comentário de pacote para o texto
		// exato e a explicação de por que o motor recusa em vez de deixar
		// consolidate rodar 3 vezes.
		log.Fatalf("workflowagent.New falhou: %v", err)
	}

	// Inalcançável enquanto o grafo acima permanecer quebrado — mantido
	// para que reverter a quebra (trocar as 3 arestas por um JoinNode +
	// AddFanIn) baste para o exercício rodar de ponta a ponta.
	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
