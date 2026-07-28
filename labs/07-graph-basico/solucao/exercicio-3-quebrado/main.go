// Exercício 3 do Lab 07 — de propósito quebrado.
//
// A pergunta do exercício: um nó cujo tipo de SAÍDA não bate com o tipo de
// ENTRADA do próximo — quando isso estoura? Na construção do grafo
// (workflow.Chain / workflowagent.New) ou só na execução?
//
// Este arquivo reproduz exatamente o bug: enrichNodeBroken está anotado
// como devolvendo (string, error) — só a severidade, um "refactor" que
// esqueceu de atualizar quem vem depois — mas renderNode continua
// declarado para receber Enriched (o struct inteiro, com Alert e Runbook
// junto). NewFunctionNode[IN, OUT] infere esses tipos da assinatura da
// função Go que você passa: aqui IN=Alert,OUT=string para o nó "enrich" e
// IN=Enriched,OUT=string para o nó "render" — dois tipos que não têm
// nenhuma relação entre si.
//
// A resposta, confirmada rodando este arquivo: workflowagent.New (que
// chama workflow.New por baixo) constrói o grafo SEM ERRO — a validação
// de tipos entre nós (validateStaticSchemas em
// reference/adk-go/workflow/validation.go:484-500) só compara
// InputSchema()/OutputSchema() quando AMBOS os lados de uma edge
// declaram um schema explícito, e workflow.NewFunctionNode (a função que
// este lab usa, diferente de NewFunctionNodeWithSchema) nunca declara
// nenhum — passa nil,nil para o construtor interno
// (reference/adk-go/workflow/function_node.go:63). Ou seja: para o
// caminho usado neste lab, a checagem de tipo entre nós não existe na
// construção; SÓ existe na execução, dentro do wrapper que cada
// FunctionNode gera em torno da sua função
// (reference/adk-go/workflow/function_node.go:251-267): ele tenta
// `input.(IN)` e, se falhar, tenta converter via JSON
// (typeutil.ConvertToWithJSONSchema) antes de desistir. Rode este
// arquivo para ver o erro real e onde exatamente ele aparece — não é no
// `workflowagent.New`, é dentro do primeiro evento que o node "render"
// tenta processar.
//
//	go run ./labs/07-graph-basico/solucao/exercicio-3-quebrado console
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/workflow"
)

// Cópia mínima e independente dos tipos/funções de ../../nodes.go — cada
// solução deste lab roda standalone, duplicação é intencional (ver
// solucao/README.md).
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

type Enriched struct {
	Alert    Alert
	Severity string
	Runbook  string
}

const (
	thresholdWarning  = 1.0
	thresholdCritical = 5.0
	thresholdPage     = 20.0
)

var runbookBySeverity = map[string]string{
	"info":     "runbooks/monitor.md",
	"warning":  "runbooks/investigate.md",
	"critical": "runbooks/escalate.md",
	"page":     "runbooks/page-oncall.md",
}

func parseAlert(raw string) (Alert, error) {
	fields := strings.Fields(raw)
	if len(fields) != 3 {
		return Alert{}, fmt.Errorf(
			"expected format \"service message errorRatePct\" (3 fields), got %d field(s) in %q",
			len(fields), raw)
	}
	rate, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return Alert{}, fmt.Errorf("errorRatePct %q is not numeric: %w", fields[2], err)
	}
	if rate < 0 || rate > 100 {
		return Alert{}, fmt.Errorf("errorRatePct must be in [0,100], got %v", rate)
	}
	return Alert{Service: fields[0], Message: fields[1], ErrorRatePct: rate}, nil
}

func severityFor(errorRatePct float64) string {
	switch {
	case errorRatePct >= thresholdPage:
		return "page"
	case errorRatePct >= thresholdCritical:
		return "critical"
	case errorRatePct >= thresholdWarning:
		return "warning"
	default:
		return "info"
	}
}

func enrich(a Alert) Enriched {
	severity := severityFor(a.ErrorRatePct)
	return Enriched{Alert: a, Severity: severity, Runbook: runbookBySeverity[severity]}
}

func render(e Enriched) string {
	return fmt.Sprintf("[%s] %s (%.1f%% error rate) severity=%s runbook=%s",
		e.Alert.Service, e.Alert.Message, e.Alert.ErrorRatePct, e.Severity, e.Runbook)
}

func main() {
	ctx := context.Background()

	parseNode := workflow.NewFunctionNode("parse", func(_ agent.Context, input string) (Alert, error) {
		return parseAlert(input)
	}, workflow.NodeConfig{})

	// QUEBRADO DE PROPÓSITO: devolve só a severidade (string), não o
	// Enriched inteiro que o nó "render" abaixo espera.
	enrichNodeBroken := workflow.NewFunctionNode("enrich", func(_ agent.Context, input Alert) (string, error) {
		return enrich(input).Severity, nil
	}, workflow.NodeConfig{})

	// Continua esperando Enriched — não foi atualizado depois do
	// "refactor" acima. É exatamente esse descompasso que o exercício pede.
	renderNode := workflow.NewFunctionNode("render", func(_ agent.Context, input Enriched) (string, error) {
		return render(input), nil
	}, workflow.NodeConfig{})

	edges := workflow.Chain(workflow.Start, parseNode, enrichNodeBroken, renderNode)

	// (1) CONSTRUÇÃO. Se o mismatch estourasse aqui, workflowagent.New
	// devolveria um erro e log.Fatalf rodaria agora.
	root, err := workflowagent.New(workflowagent.Config{
		Name:        "alert_pipeline_broken",
		Description: "Exercício 3: enrich devolve string, render espera Enriched.",
		Edges:       edges,
	})
	if err != nil {
		log.Fatalf("workflowagent.New (construção) falhou: %v", err)
	}
	log.Printf("workflowagent.New (construção) NÃO falhou — grafo %q construído normalmente "+
		"apesar do mismatch de tipos entre \"enrich\" e \"render\".", root.Name())

	// (2) EXECUÇÃO. É aqui, dentro do primeiro evento do nó "render", que
	// o mismatch aparece de verdade — ver o comentário de topo deste
	// arquivo para o porquê.
	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
