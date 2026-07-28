// Lab 07 — Graph workflow básico (Módulo 4, o princípio central: "um grafo
// é um agente").
//
// O grafo deste lab é Start → parse → enrich → render, três
// workflow.FunctionNode encadeados com workflow.Chain e envelopados por
// workflowagent.New. Cada nó é uma função Go pura de nodes.go — nenhum LLM
// entra em cena. Isso não é um atalho didático: um grafo do ADK 2.0 não
// precisa envolver um modelo em nenhum ponto. É por isso que este main.go
// nunca importa internal/labkit nem chama MustModel — não existe um
// llmagent aqui para precisar de um.
//
// O contrato entre nós é tipado: NewFunctionNode[IN, OUT] infere IN e OUT
// da assinatura da função Go que você passa. O retorno de um nó vira,
// literalmente, o argumento de entrada do próximo — parse devolve Alert,
// e é exatamente Alert que a função de enrich recebe; enrich devolve
// Enriched, e é isso que render recebe. Não existe conversão implícita
// nem um "barramento" genérico por trás: é o compilador Go garantindo (na
// maioria dos casos — ver Exercício 3 do README) que o encadeamento faz
// sentido.
//
// workflowagent.New devolve um agent.Agent comum: a mesma interface que
// llmagent.New (Lab 02) ou sequentialagent.New (Lab 06) devolvem. É essa
// interface compartilhada que sustenta "um grafo é um agente" — o valor
// devolvido aqui pode virar SubAgents de outro agent.Agent, ou (Labs
// 08-13) um nó dentro de outro grafo, sem tratamento especial em nenhum
// dos dois lados. Ver Exercício 4 do README para provar isso na prática.
//
//	go run ./labs/07-graph-basico console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/workflow"
)

func main() {
	ctx := context.Background()

	parseNode := workflow.NewFunctionNode("parse", func(_ agent.Context, input string) (Alert, error) {
		return parseAlert(input)
	}, workflow.NodeConfig{})

	enrichNode := workflow.NewFunctionNode("enrich", func(_ agent.Context, input Alert) (Enriched, error) {
		return enrich(input), nil
	}, workflow.NodeConfig{})

	renderNode := workflow.NewFunctionNode("render", func(_ agent.Context, input Enriched) (string, error) {
		return render(input), nil
	}, workflow.NodeConfig{})

	edges := workflow.Chain(workflow.Start, parseNode, enrichNode, renderNode)

	root, err := workflowagent.New(workflowagent.Config{
		Name: "alert_pipeline",
		Description: "Parses a raw \"service message errorRatePct\" alert line, enriches it with " +
			"severity and runbook, and renders a human-readable summary. No LLM involved.",
		Edges: edges,
	})
	if err != nil {
		log.Fatalf("failed to create workflow agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
