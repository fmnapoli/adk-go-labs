package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Alert é o que parseAlert extrai de uma linha crua de alerta. Nenhum
// destes três tipos (Alert, Enriched, string) sabe nada sobre workflow.Node
// — são apenas os tipos de dado que fluem entre os nós; é o
// workflow.NewFunctionNode que os amarra ao grafo em main.go.
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

// Enriched é o que enrich produz a partir de um Alert: a mesma informação,
// mais a severidade calculada e o runbook correspondente.
type Enriched struct {
	Alert    Alert
	Severity string
	Runbook  string
}

// Limiares de severidade, em pontos percentuais de taxa de erro. Cada
// limiar é inclusivo no lado de cima: rate == thresholdPage já é "page",
// não "critical". TestEnrich cobre exatamente essas bordas.
const (
	thresholdWarning  = 1.0
	thresholdCritical = 5.0
	thresholdPage     = 20.0
)

// runbookBySeverity mapeia cada severidade a um runbook fixo. Num sistema
// real isso apontaria para o corpus do Lab 05 (runbook-checkout-latency.md
// etc.); aqui é só um fixture determinístico, sem I/O — o ponto do lab é o
// grafo, não a busca de runbook.
var runbookBySeverity = map[string]string{
	"info":     "runbooks/monitor.md",
	"warning":  "runbooks/investigate.md",
	"critical": "runbooks/escalate.md",
	"page":     "runbooks/page-oncall.md",
}

// parseAlert aceita exatamente o formato "service message errorRatePct"
// (três campos separados por espaço, ex.: "checkout-api latency 4.2") e
// rejeita três formas de malformado: número errado de campos, taxa que não
// parseia como float64, e taxa fora do intervalo fechado [0,100].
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

// severityFor mapeia uma taxa de erro para uma severidade, do menos ao mais
// grave. A ordem dos casos importa: cada `case` cobre "maior ou igual a
// este limiar", do teto para baixo, então o primeiro que bater vence.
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

// enrich é pura: sem I/O, sem agent.Context, só a taxa de erro do Alert
// decidindo severidade e runbook.
func enrich(a Alert) Enriched {
	severity := severityFor(a.ErrorRatePct)
	return Enriched{Alert: a, Severity: severity, Runbook: runbookBySeverity[severity]}
}

// render é o último nó do grafo: formata o Enriched como uma linha legível
// por um humano, incluindo serviço, severidade e runbook.
func render(e Enriched) string {
	return fmt.Sprintf("[%s] %s (%.1f%% error rate) severity=%s runbook=%s",
		e.Alert.Service, e.Alert.Message, e.Alert.ErrorRatePct, e.Severity, e.Runbook)
}
