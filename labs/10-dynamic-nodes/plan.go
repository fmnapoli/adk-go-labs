// Package main — Lab 10 domain: um playbook de resposta a incidente cujo
// número e tipo de passos dependem dos dados do incidente. planSteps é a
// função pura que decide isso; main.go é quem transforma cada Step numa
// chamada real a workflow.RunNode dentro de um workflow.NewDynamicNode.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Incident é a entrada deste lab: um incidente de um serviço só, com a
// mesma forma de dado (Service + ErrorRatePct) que labs/01-tools/sre.go's
// serviceFleet e o classify do Lab 08 usam — os limiares abaixo são os
// mesmos dois números do Lab 08 (thresholdTicket=1.0, thresholdPage=20.0),
// só renomeados para o vocabulário deste lab (degraded/outage). Ao
// contrário do Alert do Lab 07/08, Incident não carrega Message: o plano
// aqui depende só de ErrorRatePct, então um terceiro campo não usado por
// ninguém só adicionaria ruído.
type Incident struct {
	Service      string
	ErrorRatePct float64
}

// parseIncident aceita "service errorRatePct" (dois campos separados por
// espaço, ex.: "auth-gateway 71.5") — mesmo estilo de validação de
// parseAlert (Lab 07/08), com um campo a menos porque Incident não tem
// Message.
func parseIncident(raw string) (Incident, error) {
	fields := strings.Fields(raw)
	if len(fields) != 2 {
		return Incident{}, fmt.Errorf(
			"expected format \"service errorRatePct\" (2 fields), got %d field(s) in %q",
			len(fields), raw)
	}

	rate, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return Incident{}, fmt.Errorf("errorRatePct %q is not numeric: %w", fields[1], err)
	}
	if rate < 0 || rate > 100 {
		return Incident{}, fmt.Errorf("errorRatePct must be in [0,100], got %v", rate)
	}

	return Incident{Service: fields[0], ErrorRatePct: rate}, nil
}

// Os mesmos dois limiares do Lab 08 (thresholdTicket/thresholdPage,
// triage.go:57-58), renomeados para o vocabulário de severidade deste lab.
const (
	thresholdDegraded = 1.0
	thresholdOutage   = 20.0
)

// Os três nomes de severidade que severityTier devolve.
const (
	tierHealthy  = "healthy"
	tierDegraded = "degraded"
	tierOutage   = "outage"
)

// severityTier classifica a taxa de erro nos mesmos três buckets que o
// Lab 08's classify usa para escolher rota (page/ticket/ignore) — aqui o
// resultado não vira uma Route, vira o critério que planSteps usa para
// decidir o TAMANHO e o CONTEÚDO do plano.
func severityTier(errorRatePct float64) string {
	switch {
	case errorRatePct >= thresholdOutage:
		return tierOutage
	case errorRatePct >= thresholdDegraded:
		return tierDegraded
	default:
		return tierHealthy
	}
}

// StepKind identifica qual nó filho um Step despacha via workflow.RunNode
// dentro do corpo do dynamic node (main.go). São só três: o mesmo StepKind
// pode aparecer mais de uma vez no MESMO plano (ver StepCheck abaixo) —
// é exatamente esse caso que motiva workflow.WithRunID.
type StepKind string

const (
	// StepCheck consulta o status atual do serviço. Aparece duas vezes num
	// plano de outage: uma vez antes do restart (RunTag "pre"), outra
	// depois (RunTag "post", verificando se o restart resolveu) — o MESMO
	// nó "check", chamado duas vezes na mesma ativação do dynamic node.
	StepCheck StepKind = "check"
	// StepRestart reinicia o serviço. Só aparece em planos de outage.
	StepRestart StepKind = "restart"
	// StepNotify avisa um humano (ticket ou page, dependendo da
	// severidade). Aparece em planos de degraded e outage, nunca em
	// healthy.
	StepNotify StepKind = "notify"
)

// Step é uma entrada do plano que planSteps monta. RunTag é o identificador
// estável que main.go passa para workflow.WithRunID — precisa ser único
// dentro do plano (não precisa ser único entre incidentes diferentes: cada
// execução do dynamic node tem seu próprio contador/escopo).
type Step struct {
	Kind   StepKind
	RunTag string
}

// planSteps é a função pura deste lab: decide, a partir só de
// Incident.ErrorRatePct, quantos passos rodar e de que tipo — a
// "topologia" que só existe depois de olhar os dados, o problema que um
// grafo estático (Labs 07-09) não consegue expressar porque suas arestas
// são fixas em tempo de compilação.
//
// Três planos possíveis, por severityTier:
//   - healthy:  [check]                            (1 passo)
//   - degraded: [check, notify]                     (2 passos)
//   - outage:   [check, restart, check, notify]      (4 passos)
//
// planSteps não toca agent.Context, não faz I/O, não decide QUEM roda cada
// passo (isso é main.go, no corpo do DynamicFn) — só QUANTOS e QUAIS.
func planSteps(incident Incident) []Step {
	switch severityTier(incident.ErrorRatePct) {
	case tierOutage:
		return []Step{
			{Kind: StepCheck, RunTag: "pre"},
			{Kind: StepRestart, RunTag: "restart"},
			{Kind: StepCheck, RunTag: "post"},
			{Kind: StepNotify, RunTag: "notify"},
		}
	case tierDegraded:
		return []Step{
			{Kind: StepCheck, RunTag: "pre"},
			{Kind: StepNotify, RunTag: "notify"},
		}
	default:
		return []Step{
			{Kind: StepCheck, RunTag: "pre"},
		}
	}
}

// StepResult é o que cada nó filho (check/restart/notify, main.go) devolve.
// Branch e Scope são preenchidos pelo próprio corpo do nó a partir de
// ctx.Branch()/ctx.IsolationScope() — não é o dynamic node quem os
// carimba depois; é o filho relatando o que ele mesmo observou, o jeito que
// o brief pediu para tornar WithUseSubBranch/WithIsolationScope observáveis
// em vez de só afirmados.
type StepResult struct {
	Kind    StepKind
	Service string
	Summary string
	Branch  string
	Scope   string
}

// checkStep é o corpo do nó "check": resume o status atual do serviço.
func checkStep(service string, errorRatePct float64) string {
	return fmt.Sprintf("%s at %.1f%% error rate (%s)", service, errorRatePct, severityTier(errorRatePct))
}

// restartStep é o corpo do nó "restart": simula reiniciar o serviço.
func restartStep(service string) string {
	return fmt.Sprintf("restart issued for %s", service)
}

// notifyStep é o corpo do nó "notify": abre um ticket (degraded) ou pagina
// on-call (outage) — a mesma distinção page/ticket do Lab 08's classify,
// só que aqui vira texto em vez de Route.
func notifyStep(service string, errorRatePct float64) string {
	tier := severityTier(errorRatePct)
	if tier == tierOutage {
		return fmt.Sprintf("paged on-call for %s (outage, %.1f%% error rate)", service, errorRatePct)
	}
	return fmt.Sprintf("ticket opened for %s (%s, %.1f%% error rate)", service, tier, errorRatePct)
}

// renderReport formata os StepResult de um plano completo — mesma
// convenção "prefixo distinguível" dos Labs 08/09 (PAGE:/REPORT:), aqui
// PLAYBOOK:, para que um teste no nível do grafo (plan_test.go) e o console
// consigam identificar sem ambiguidade que foi o dynamic node quem
// terminou, e com quantos passos.
func renderReport(incident Incident, results []StepResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PLAYBOOK: %s (%.1f%% error rate, %d step(s))\n", incident.Service, incident.ErrorRatePct, len(results))
	for _, r := range results {
		fmt.Fprintf(&b, "- %s: %s\n", r.Kind, r.Summary)
	}
	return strings.TrimRight(b.String(), "\n")
}
