// Lab 11 — Human-in-the-loop (Módulo 4, último lab).
//
// Grafo: plan → approve (HITL) → execute.
//
//	plan    valida o serviço contra o fixture (mesmos 4 nomes/valores de
//	        labs/01-tools/sre.go's serviceFleet) e monta um RestartPlan.
//	approve pausa o grafo com workflow.NewRequestInputEvent/ResumeOrRequestInput
//	        e espera uma Approval humana — ver approval.go para o contrato.
//	execute só roda depois de approve concluir; se Approval.Decision for
//	        "approve", incrementa restartTicket (o "efeito colateral" real —
//	        ver Exercício 4 em solucao/exercicio-4-quebrado/).
//
// # Handoff × re-entry, uma linha de código
//
// A única diferença entre os dois modos é workflow.NodeConfig.RerunOnResume
// no nó approve — alternado por ADK_LAB_HITL (handoff, o default do motor
// quando nil; ou reentry). approveFn (abaixo) usa
// workflow.ResumeOrRequestInput nos dois modos; a diferença observável não
// está em qual código roda no PRIMEIRO turno (idêntico nos dois modos) e sim
// em qual código roda DEPOIS do humano responder:
//
//   - handoff (RerunOnResume = &false): workflow.Resume entrega a resposta
//     validada contra approvalResponseSchema DIRETO para execute, como
//     Output do nó approve. approveFn NUNCA roda de novo — o "reason vazio
//     vira uma mensagem default" logo abaixo, dentro de approveFn, nunca
//     executa.
//   - reentry (RerunOnResume = &true): approve é reativado do zero;
//     approveFn roda de novo, ctx.ResumedInput devolve a mesma resposta
//     validada, e desta vez o default de Reason roda de verdade.
//
// A prova disso, rodada de verdade nos dois modos, está no README
// (seção Teoria) e no relatório de verificação deste lab.
//
// # Dois modos de execução
//
//	go run ./labs/11-human-in-the-loop console
//	go run ./labs/11-human-in-the-loop resume <session-id>
//
// "console" é o launcher padrão (full.NewLauncher), o mesmo dos Labs 07-10 —
// ele já resolve pause/resume DENTRO de um processo só (o motor entrega a
// resposta do FunctionResponse ao nó certo automaticamente, ver
// agent/workflowagent/workflow.go:96-118, lido por inteiro antes deste
// lab). "resume <id>" é o driver mínimo deste lab (abaixo, mesmo padrão do
// Lab 03: reference/adk-go não tem NENHUM launcher que aceite retomar uma
// sessão por ID — console.go:94-97 sempre cria sessão nova) — é o único
// jeito de provar que uma pausa sobrevive a matar o processo: rodar
// "resume proof-1" até pausar, matar (kill -9, não Ctrl-D), subir
// "resume proof-1" de novo num processo NOVO e ver o grafo terminar a
// partir do approve pausado.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/glebarez/sqlite"
	"google.golang.org/genai"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
	"google.golang.org/adk/v2/workflow"
)

// dbPath é onde o backend sqlite grava — arquivo próprio deste lab (não o
// mesmo do Lab 03) para não misturar sessões dos dois labs no mesmo
// arquivo. /data/ já está no .gitignore.
const dbPath = "./data/hitl.db"

// resumeAppName/resumeUserID escopam as sessões do modo "resume" — nomes
// diferentes de "console_app"/"console_user" (hardcoded dentro do próprio
// console launcher, console.go:87) de propósito, mesma razão do Lab 03.
const (
	resumeAppName = "hitl_lab_resume"
	resumeUserID  = "sre_operator"
)

// fleet reproduz os mesmos 4 serviços e os mesmos números de
// labs/01-tools/sre.go's serviceFleet (checkout-api degraded 4.2%,
// payments-worker healthy 0.01%, search-indexer healthy 0.3%, auth-gateway
// outage 71.5%) — fixture consistente entre labs, não um novo dado
// inventado para este.
var fleet = map[string]struct {
	status       string
	errorRatePct float64
}{
	"checkout-api":    {status: "degraded", errorRatePct: 4.2},
	"payments-worker": {status: "healthy", errorRatePct: 0.01},
	"search-indexer":  {status: "healthy", errorRatePct: 0.3},
	"auth-gateway":    {status: "outage", errorRatePct: 71.5},
}

// RestartPlan é a saída do nó plan e a entrada do nó approve.
type RestartPlan struct {
	Service string `json:"service"`
	Reason  string `json:"reason"`
}

// ExecuteResult é a saída terminal do grafo.
type ExecuteResult struct {
	Decision ApprovalDecision `json:"decision"`
	Detail   string           `json:"detail"`
}

// restartTicket é o "efeito colateral real" que execute produz quando a
// decisão é approve — um contador monotônico, mesmo idioma do Lab 10
// ("restart real-execution #%d"), que serve de prova de quantas vezes o
// restart de fato aconteceu. Neste lab (approve nunca reativa execute) ele
// sempre incrementa exatamente 1 vez por corrida aprovada; em
// solucao/exercicio-4-quebrado/ o mesmo idioma prova o oposto.
var restartTicket int32

// planFn valida o serviço contra fleet e recusa restart de serviço
// saudável — não existe "aprovar o restart de um serviço saudável" neste
// lab, a decisão de PRECISAR de aprovação é tomada aqui, antes do HITL.
func planFn(_ agent.Context, raw string) (RestartPlan, error) {
	service := strings.ToLower(strings.TrimSpace(raw))
	if service == "" {
		return RestartPlan{}, fmt.Errorf("plan: empty service name")
	}
	st, ok := fleet[service]
	if !ok {
		return RestartPlan{}, fmt.Errorf("plan: unknown service %q", service)
	}
	if st.status == "healthy" {
		return RestartPlan{}, fmt.Errorf("plan: %s is healthy (%.2f%% error rate), no restart needed", service, st.errorRatePct)
	}
	return RestartPlan{
		Service: service,
		Reason:  fmt.Sprintf("%s at %.2f%% error rate (%s)", service, st.errorRatePct, st.status),
	}, nil
}

// approveFn é o nó HITL. InterruptID embute ctx.InvocationID(): estável
// entre reativações de UMA corrida (resume reusa o invocation ID que
// pausou — runner/run_node.go:364-383, resolveInvocationID, lido antes
// deste lab), mas único entre corridas — mesma razão do
// examples/workflow/hitl_rerun/main.go:56-61.
func approveFn(ctx agent.Context, plan RestartPlan, emit func(*session.Event) error) (Approval, error) {
	reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		InterruptID:    "approve_restart-" + ctx.InvocationID(),
		Message:        fmt.Sprintf("Approve restart of %s? (%s)", plan.Service, plan.Reason),
		Payload:        plan,
		ResponseSchema: approvalResponseSchema,
	})
	if err != nil {
		return Approval{}, err
	}

	approval, err := parseApproval(reply)
	if err != nil {
		return Approval{}, err
	}

	// Só roda em re-entry: em handoff, ns.Output vira a resposta validada
	// direto (resume.go:167-179), approveFn nunca é chamada de novo, e este
	// default nunca aplica — ver comentário de topo do arquivo e o README.
	if approval.Reason == "" {
		approval.Reason = "no reason given (defaulted by approve node — only runs in re-entry mode)"
	}
	return approval, nil
}

// executeFn só roda depois que approve conclui (handoff) ou reativa e
// conclui (re-entry) — nunca é o nó que pausa. O efeito colateral
// (restartTicket) só acontece quando a decisão é approve.
func executeFn(_ agent.Context, approval Approval) (ExecuteResult, error) {
	if approval.Decision != DecisionApprove {
		return ExecuteResult{
			Decision: approval.Decision,
			Detail:   fmt.Sprintf("restart skipped: decision=%s reason=%q", approval.Decision, approval.Reason),
		}, nil
	}
	n := atomic.AddInt32(&restartTicket, 1)
	return ExecuteResult{
		Decision: approval.Decision,
		Detail:   fmt.Sprintf("restart issued, ticket #%d (reason: %s)", n, approval.Reason),
	}, nil
}

// buildWorkflow monta o grafo. reentry escolhe RerunOnResume do nó approve
// explicitamente (&true ou &false, nunca nil) — ver hitlModeFromEnv.
func buildWorkflow(reentry bool) (agent.Agent, error) {
	rerun := reentry

	planNode := workflow.NewFunctionNode("plan", planFn, workflow.NodeConfig{})
	approveNode := workflow.NewEmittingFunctionNode[RestartPlan, Approval]("approve", approveFn,
		workflow.NodeConfig{RerunOnResume: &rerun})
	executeNode := workflow.NewFunctionNode("execute", executeFn, workflow.NodeConfig{})

	return workflowagent.New(workflowagent.Config{
		Name:        "restart_approval",
		Description: "Plans a service restart, pauses for human approval (HITL), then executes it.",
		Edges:       workflow.Chain(workflow.Start, planNode, approveNode, executeNode),
	})
}

// hitlModeFromEnv lê ADK_LAB_HITL (handoff default, reentry) e devolve o
// bool que buildWorkflow embrulha em RerunOnResume. Feito como função
// própria (em vez de ler os.Getenv direto em main) para que os testes
// chamem buildWorkflow(true/false) sem tocar variável de ambiente — duas
// goroutines de teste lendo/escrevendo o mesmo env var em paralelo
// correriam risco de corrida; um bool explícito não tem esse problema.
func hitlModeFromEnv() bool {
	switch v := os.Getenv("ADK_LAB_HITL"); v {
	case "", "handoff":
		return false
	case "reentry":
		return true
	default:
		log.Fatalf("ADK_LAB_HITL=%q inválido, use \"handoff\" (default) ou \"reentry\"", v)
		return false
	}
}

func main() {
	ctx := context.Background()

	svc, err := newSessionService()
	if err != nil {
		log.Fatalf("failed to create session service: %v", err)
	}

	root, err := buildWorkflow(hitlModeFromEnv())
	if err != nil {
		log.Fatalf("failed to build workflow: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "resume" {
		runResume(ctx, svc, root, os.Args[2:])
		return
	}

	config := &launcher.Config{SessionService: svc, AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// newSessionService escolhe o backend por ADK_LAB_SESSION — mesmo padrão
// do Lab 03 (03-sessions-estado/main.go:170-201). HITL durável (Passo 6)
// exige "sqlite"; "memory" (o default) chega para os Passos 2-5, que só
// precisam sobreviver DENTRO de um processo.
func newSessionService() (session.Service, error) {
	switch backend := os.Getenv("ADK_LAB_SESSION"); backend {
	case "", "memory":
		return session.InMemoryService(), nil
	case "sqlite":
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", filepath.Dir(dbPath), err)
		}
		quietGorm := &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)}
		svc, err := database.NewSessionService(sqlite.Open(dbPath), quietGorm)
		if err != nil {
			return nil, fmt.Errorf("open sqlite at %s: %w", dbPath, err)
		}
		if err := database.AutoMigrate(svc); err != nil {
			return nil, fmt.Errorf("automigrate: %w", err)
		}
		return svc, nil
	default:
		return nil, fmt.Errorf("unknown ADK_LAB_SESSION %q, want \"memory\" or \"sqlite\"", backend)
	}
}

// pendingInterrupt é o único dado que o driver "resume" precisa de um
// prompt HITL pendente: o InterruptID (pra montar a resposta) e a Message
// (pra mostrar ao operador). Versão deliberadamente mínima do
// cmd/launcher/console/hitl.go:pendingInterrupt — este lab só emite
// interrupts do tipo workflow.WorkflowInputFunctionCallName, nunca
// toolconfirmation, então não precisa do dispatch por nome que hitl.go
// tem.
type pendingInterrupt struct {
	id      string
	message string
}

// extractPending devolve o pending interrupt de UM evento, se ele carregar
// um FunctionCall de workflow input referenciado em LongRunningToolIDs —
// a mesma condição que Event.IsFinalResponse() usa (request_input.go:44-50).
func extractPending(ev *session.Event) (pendingInterrupt, bool) {
	if ev == nil || len(ev.LongRunningToolIDs) == 0 || ev.Content == nil {
		return pendingInterrupt{}, false
	}
	ids := make(map[string]bool, len(ev.LongRunningToolIDs))
	for _, id := range ev.LongRunningToolIDs {
		ids[id] = true
	}
	for _, p := range ev.Content.Parts {
		fc := p.FunctionCall
		if fc == nil || fc.Name != workflow.WorkflowInputFunctionCallName || !ids[fc.ID] {
			continue
		}
		msg, _ := fc.Args["message"].(string)
		return pendingInterrupt{id: fc.ID, message: msg}, true
	}
	return pendingInterrupt{}, false
}

// collectPendingFromTurn varre só os eventos de UM turno (o que r.Run
// acabou de devolver) — equivalente a
// cmd/launcher/console/hitl.go:collectPendingInterrupts, mas escopado a um
// interrupt (este grafo só levanta um por vez).
func collectPendingFromTurn(events []*session.Event) (pendingInterrupt, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if p, ok := extractPending(events[i]); ok {
			return p, true
		}
	}
	return pendingInterrupt{}, false
}

// findPendingInterrupt varre o HISTÓRICO INTEIRO de uma sessão recém
// carregada (session.Service.Get, em processo NOVO) e devolve o interrupt
// mais recente que ainda não tem uma FunctionResponse casando o ID —
// diferente de collectPendingFromTurn, que confia que "só o último turno
// pode ter um pendente" (verdade dentro de UM processo, onde o driver já
// respondeu tudo que apareceu antes). Depois de matar e subir o processo
// de novo não existe esse "turno anterior" em memória — só o log de
// eventos persistido — então esta função precisa filtrar as respostas já
// dadas, não só olhar o evento mais recente.
func findPendingInterrupt(events session.Events) (pendingInterrupt, bool) {
	answered := map[string]bool{}
	for i := 0; i < events.Len(); i++ {
		ev := events.At(i)
		if ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if p.FunctionResponse != nil {
				answered[p.FunctionResponse.ID] = true
			}
		}
	}
	for i := events.Len() - 1; i >= 0; i-- {
		if p, ok := extractPending(events.At(i)); ok && !answered[p.id] {
			return p, true
		}
	}
	return pendingInterrupt{}, false
}

// approvalResponseFromLine constrói o Response de um FunctionResponse a
// partir de UMA linha digitada pelo operador — mesma forma de
// cmd/launcher/console/hitl.go:workflowInputResponseFromUserInput: JSON
// primeiro (permite responder o objeto inteiro, ex.:
// `{"decision":"reject","reason":"aguardar"}`), senão trata a linha como
// "decision [reason...]" (ex.: "approve" ou "reject aguardar postmortem").
// Digitar qualquer palavra que não seja approve/reject (ex.: "maybe")
// reproduz de propósito o Exercício 1 (ErrInvalidResumeResponse).
func approvalResponseFromLine(line string) map[string]any {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err == nil {
		return parsed
	}
	parts := strings.SplitN(line, " ", 2)
	resp := map[string]any{"decision": parts[0]}
	if len(parts) == 2 {
		resp["reason"] = parts[1]
	}
	return resp
}

// renderOutput formata Event.Output pro console: string como está, o
// resto como JSON compacto — mesmo idioma de console.go:renderOutput.
func renderOutput(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprint(v)
}

// runResume é o driver mínimo deste lab: Get-then-Create no session.Service
// por um ID escolhido por quem chama (nenhum launcher do ADK aceita isso —
// mesmo achado do Lab 03, 03-sessions-estado/main.go:49-54), MAIS
// consciência de HITL (findPendingInterrupt/collectPendingFromTurn) que o
// Lab 03 não precisava. É o mecanismo real por trás do Passo 6 — matar o
// processo aqui e subir de novo com o MESMO <session-id> é o que prova
// durabilidade, não uma simulação.
func runResume(ctx context.Context, svc session.Service, root agent.Agent, args []string) {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./labs/11-human-in-the-loop resume <session-id>")
		os.Exit(1)
	}
	sessionID := args[0]

	var sess session.Session
	if getResp, err := svc.Get(ctx, &session.GetRequest{
		AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
	}); err == nil {
		sess = getResp.Session
		fmt.Printf("sessão %q retomada — %d evento(s) já gravado(s)\n", sessionID, sess.Events().Len())
	} else {
		createResp, err := svc.Create(ctx, &session.CreateRequest{
			AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
		})
		if err != nil {
			log.Fatalf("failed to create session %q: %v", sessionID, err)
		}
		sess = createResp.Session
		fmt.Printf("sessão %q criada (não existia)\n", sessionID)
	}

	r, err := runner.New(runner.Config{AppName: resumeAppName, Agent: root, SessionService: svc})
	if err != nil {
		log.Fatalf("failed to create runner: %v", err)
	}

	pending, hasPending := findPendingInterrupt(sess.Events())
	if hasPending {
		fmt.Printf("Agent -> %s\n", pending.message)
	}
	fmt.Print("User -> ")

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var userMsg *genai.Content
		if hasPending {
			userMsg = &genai.Content{
				Role: string(genai.RoleUser),
				Parts: []*genai.Part{{
					FunctionResponse: &genai.FunctionResponse{
						ID:       pending.id,
						Name:     workflow.WorkflowInputFunctionCallName,
						Response: approvalResponseFromLine(line),
					},
				}},
			}
		} else {
			userMsg = genai.NewContentFromText(line, genai.RoleUser)
		}

		fmt.Print("\nAgent -> ")
		var turnEvents []*session.Event
		var finalOutput any
		for event, err := range r.Run(ctx, resumeUserID, sessionID, userMsg, agent.RunConfig{}) {
			if err != nil {
				fmt.Printf("\nAGENT_ERROR: %v\n", err)
				continue
			}
			turnEvents = append(turnEvents, event)
			if event.Output != nil {
				finalOutput = event.Output
			}
		}
		if finalOutput != nil {
			fmt.Print(renderOutput(finalOutput))
		}

		pending, hasPending = collectPendingFromTurn(turnEvents)
		if hasPending {
			fmt.Printf("\nAgent -> %s\n", pending.message)
		}
		fmt.Print("\nUser -> ")
	}
	fmt.Println()
}
