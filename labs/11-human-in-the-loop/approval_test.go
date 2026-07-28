package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"google.golang.org/genai"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
	"google.golang.org/adk/v2/workflow"
)

// TestParseApproval cobre as três formas de resposta ruim que a Teoria do
// README descreve (ausente, malformada, fora do enum) mais o caminho feliz
// nas duas decisões possíveis. Rodado ANTES da implementação real (Passo a
// passo 1) contra um stub que sempre devolvia Approval{Decision: "approve"}
// — ver README para a transcrição vermelha.
func TestParseApproval(t *testing.T) {
	tests := []struct {
		name        string
		raw         any
		want        Approval
		wantErr     bool
		errContains string
	}{
		{
			name: "approve sem motivo",
			raw:  map[string]any{"decision": "approve"},
			want: Approval{Decision: DecisionApprove},
		},
		{
			name: "approve com motivo",
			raw:  map[string]any{"decision": "approve", "reason": "on-call confirmou o alerta"},
			want: Approval{Decision: DecisionApprove, Reason: "on-call confirmou o alerta"},
		},
		{
			name: "reject com motivo",
			raw:  map[string]any{"decision": "reject", "reason": "aguardar postmortem"},
			want: Approval{Decision: DecisionReject, Reason: "aguardar postmortem"},
		},
		{
			name: "Approval já tipado passa direto",
			raw:  Approval{Decision: DecisionReject, Reason: "duplicado"},
			want: Approval{Decision: DecisionReject, Reason: "duplicado"},
		},
		{
			name:        "ausente: raw nil",
			raw:         nil,
			wantErr:     true,
			errContains: "missing response",
		},
		{
			name:        "malformada: string solta em vez de objeto",
			raw:         "approve",
			wantErr:     true,
			errContains: "malformed response",
		},
		{
			name:        "malformada: array em vez de objeto",
			raw:         []any{"approve"},
			wantErr:     true,
			errContains: "malformed response",
		},
		{
			name:        "malformada: número em vez de objeto",
			raw:         42,
			wantErr:     true,
			errContains: "malformed response",
		},
		{
			name:        "fora do enum: decision desconhecida",
			raw:         map[string]any{"decision": "maybe"},
			wantErr:     true,
			errContains: `"maybe" is not one of`,
		},
		{
			name:        "fora do enum: decision vazia (campo ausente do map)",
			raw:         map[string]any{"reason": "sem decisão"},
			wantErr:     true,
			errContains: `"" is not one of`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseApproval(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseApproval(%#v) = %+v, nil; want error containing %q", tc.raw, got, tc.errContains)
				}
				if !strings.Contains(err.Error(), tc.errContains) {
					t.Errorf("parseApproval(%#v) error = %q, want it to contain %q", tc.raw, err.Error(), tc.errContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseApproval(%#v) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseApproval(%#v) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}

// runTurn roda um turno e devolve os eventos coletados mais o primeiro erro
// yielded pelo runner (se algum) — helper compartilhado pelos testes de
// grafo abaixo, todos rodando sobre runner.NewInMemory (sem LLM, sem rede,
// mesmo padrão de labs/09-fanout-fanin/investigators_test.go's
// TestGraph_FanOutFanIn).
func runTurn(t *testing.T, r *runner.Runner, userID, sessionID string, msg *genai.Content) ([]*session.Event, error) {
	t.Helper()
	var events []*session.Event
	var firstErr error
	for event, err := range r.Run(t.Context(), userID, sessionID, msg, agent.RunConfig{}) {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		events = append(events, event)
	}
	return events, firstErr
}

// pendingID extrai o InterruptID do turno que pausou — o mesmo formato de
// evento que main.go's extractPending lê, mas os testes fazem a asserção
// por conta própria em vez de reusar o helper de produção, para que um bug
// em extractPending não mascare um bug no grafo.
func pendingID(t *testing.T, events []*session.Event) string {
	t.Helper()
	for _, ev := range events {
		if ev.RequestedInput != nil {
			return ev.RequestedInput.InterruptID
		}
	}
	t.Fatalf("nenhum evento com RequestedInput entre %d evento(s) — grafo não pausou", len(events))
	return ""
}

// approvalFunctionResponse monta o Content de resposta ao interrupt —
// equivalente, para os testes, do que main.go's runResume monta a partir
// de uma linha digitada (approvalResponseFromLine) — aqui construído
// direto a partir de um map[string]any para que os testes possam submeter
// payloads deliberadamente inválidos (Exercício 1).
func approvalFunctionResponse(interruptID string, response map[string]any) *genai.Content {
	return &genai.Content{
		Role: string(genai.RoleUser),
		Parts: []*genai.Part{{
			FunctionResponse: &genai.FunctionResponse{
				ID:       interruptID,
				Name:     workflow.WorkflowInputFunctionCallName,
				Response: response,
			},
		}},
	}
}

// executeResultFrom varre os eventos de um turno pelo Output terminal do
// nó execute.
func executeResultFrom(events []*session.Event) (ExecuteResult, bool) {
	for _, ev := range events {
		if r, ok := ev.Output.(ExecuteResult); ok {
			return r, true
		}
	}
	return ExecuteResult{}, false
}

// TestGraph_Handoff_SkipsApproveNodeOnResume é a prova de ponta a ponta do
// modo handoff (RerunOnResume = &false, o default do lab):
// plan → approve pausa → resume entrega a resposta validada DIRETO pro
// execute, sem approveFn rodar de novo — por isso Detail não carrega o
// default de Reason que só approveFn aplicaria.
func TestGraph_Handoff_SkipsApproveNodeOnResume(t *testing.T) {
	root, err := buildWorkflow(false)
	if err != nil {
		t.Fatalf("buildWorkflow(false): %v", err)
	}
	r, err := runner.NewInMemory("lab11-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	events, err := runTurn(t, r, "test-user", "handoff-session", genai.NewContentFromText("auth-gateway", genai.RoleUser))
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	id := pendingID(t, events)

	// Sem "reason" — approveFn (se rodasse) aplicaria o default; em
	// handoff ela não roda.
	events, err = runTurn(t, r, "test-user", "handoff-session", approvalFunctionResponse(id, map[string]any{"decision": "approve"}))
	if err != nil {
		t.Fatalf("resume turn: %v", err)
	}
	result, ok := executeResultFrom(events)
	if !ok {
		t.Fatalf("nenhum ExecuteResult entre %d evento(s) do turno de resume", len(events))
	}
	if result.Decision != DecisionApprove {
		t.Errorf("Decision = %q, want %q", result.Decision, DecisionApprove)
	}
	if strings.Contains(result.Detail, "no reason given") {
		t.Errorf("Detail = %q — contém o default de approveFn, mas em handoff approveFn NUNCA roda de novo", result.Detail)
	}
}

// TestGraph_Reentry_RerunsApproveNodeOnResume é o mesmo cenário com
// RerunOnResume = &true: approve É reativado do zero no resume, então o
// default de Reason (dentro de approveFn) roda de verdade e aparece em
// Detail — a diferença observável que o Exercício 3 pede para descrever.
func TestGraph_Reentry_RerunsApproveNodeOnResume(t *testing.T) {
	root, err := buildWorkflow(true)
	if err != nil {
		t.Fatalf("buildWorkflow(true): %v", err)
	}
	r, err := runner.NewInMemory("lab11-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	events, err := runTurn(t, r, "test-user", "reentry-session", genai.NewContentFromText("auth-gateway", genai.RoleUser))
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	id := pendingID(t, events)

	events, err = runTurn(t, r, "test-user", "reentry-session", approvalFunctionResponse(id, map[string]any{"decision": "approve"}))
	if err != nil {
		t.Fatalf("resume turn: %v", err)
	}
	result, ok := executeResultFrom(events)
	if !ok {
		t.Fatalf("nenhum ExecuteResult entre %d evento(s) do turno de resume", len(events))
	}
	if result.Decision != DecisionApprove {
		t.Errorf("Decision = %q, want %q", result.Decision, DecisionApprove)
	}
	if !strings.Contains(result.Detail, "no reason given") {
		t.Errorf("Detail = %q — esperava o default de approveFn (approve reativou em re-entry, mas Detail não mostra isso)", result.Detail)
	}
}

// TestGraph_ErrInvalidResumeResponse reproduz o Exercício 1: um payload de
// resume que viola approvalResponseSchema (decision fora do enum
// approve/reject) faz workflow.Resume devolver ErrInvalidResumeResponse —
// ANTES de approveFn ou parseApproval verem o valor.
func TestGraph_ErrInvalidResumeResponse(t *testing.T) {
	root, err := buildWorkflow(false)
	if err != nil {
		t.Fatalf("buildWorkflow(false): %v", err)
	}
	r, err := runner.NewInMemory("lab11-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	events, err := runTurn(t, r, "test-user", "invalid-session", genai.NewContentFromText("auth-gateway", genai.RoleUser))
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	id := pendingID(t, events)

	_, err = runTurn(t, r, "test-user", "invalid-session", approvalFunctionResponse(id, map[string]any{"decision": "maybe"}))
	if err == nil {
		t.Fatal("resume com decision=\"maybe\" não retornou erro, queria ErrInvalidResumeResponse")
	}
	if !errors.Is(err, workflow.ErrInvalidResumeResponse) {
		t.Errorf("err = %v, want errors.Is(err, workflow.ErrInvalidResumeResponse)", err)
	}
	t.Logf("texto real do erro: %v", err)
}

// TestGraph_ErrNothingToResume reproduz o Exercício 2: depois que um
// resume já consumiu um InterruptID (o nó approve concluiu, Interrupts foi
// limpo — resume.go:176), submeter uma SEGUNDA resposta para o MESMO ID
// não bate em nenhum nó esperando e devolve ErrNothingToResume.
func TestGraph_ErrNothingToResume(t *testing.T) {
	root, err := buildWorkflow(false)
	if err != nil {
		t.Fatalf("buildWorkflow(false): %v", err)
	}
	r, err := runner.NewInMemory("lab11-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	events, err := runTurn(t, r, "test-user", "duplicate-session", genai.NewContentFromText("auth-gateway", genai.RoleUser))
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	id := pendingID(t, events)

	if _, err := runTurn(t, r, "test-user", "duplicate-session", approvalFunctionResponse(id, map[string]any{"decision": "approve"})); err != nil {
		t.Fatalf("first resume (deveria ter sucesso): %v", err)
	}

	// Mesmo InterruptID, resposta válida — mas o pedido já foi consumido.
	_, err = runTurn(t, r, "test-user", "duplicate-session", approvalFunctionResponse(id, map[string]any{"decision": "approve"}))
	if err == nil {
		t.Fatal("segundo resume com o mesmo InterruptID não retornou erro, queria ErrNothingToResume")
	}
	if !errors.Is(err, workflow.ErrNothingToResume) {
		t.Errorf("err = %v, want errors.Is(err, workflow.ErrNothingToResume)", err)
	}
	t.Logf("texto real do erro: %v", err)
}

// TestGraph_SurvivesAcrossIndependentSessionServiceInstances é a prova
// automatizada (determinística, sem matar processo de verdade — essa
// prova ao vivo está no README/relatório de verificação) de que a pausa
// sobrevive a "reabrir do zero": duas *database.SessionService
// INDEPENDENTES (nenhum estado Go compartilhado, só o mesmo arquivo
// sqlite em disco) — a primeira roda até pausar, a segunda (criada depois,
// sem nunca ter visto a primeira rodar) resume e conclui. Isso é
// exatamente o que dois processos diferentes veriam: um session.Service
// novo, sem estado em memória, lendo a MESMA sessão do disco.
func TestGraph_SurvivesAcrossIndependentSessionServiceInstances(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "hitl-restart-proof.db")
	quietGorm := &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)}

	newSvc := func() session.Service {
		svc, err := database.NewSessionService(sqlite.Open(dbPath), quietGorm)
		if err != nil {
			t.Fatalf("open sqlite at %s: %v", dbPath, err)
		}
		if err := database.AutoMigrate(svc); err != nil {
			t.Fatalf("automigrate: %v", err)
		}
		return svc
	}

	root, err := buildWorkflow(false)
	if err != nil {
		t.Fatalf("buildWorkflow(false): %v", err)
	}

	const sessionID = "restart-proof-test"

	// "Processo A": cria a sessão, roda até pausar.
	svcA := newSvc()
	if _, err := svcA.Create(t.Context(), &session.CreateRequest{
		AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
	}); err != nil {
		t.Fatalf("svcA.Create: %v", err)
	}
	rA, err := runner.New(runner.Config{AppName: resumeAppName, Agent: root, SessionService: svcA})
	if err != nil {
		t.Fatalf("runner.New (A): %v", err)
	}
	events, err := runTurn(t, rA, resumeUserID, sessionID, genai.NewContentFromText("auth-gateway", genai.RoleUser))
	if err != nil {
		t.Fatalf("processo A, primeiro turno: %v", err)
	}
	id := pendingID(t, events)
	// svcA/rA saem de escopo aqui — nada os mantém vivos além do arquivo
	// sqlite, exatamente como matar o processo A faria.

	// "Processo B": abre um session.Service NOVO sobre o MESMO arquivo,
	// Get (não Create) — a sessão já existe em disco.
	svcB := newSvc()
	getResp, err := svcB.Get(t.Context(), &session.GetRequest{
		AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
	})
	if err != nil {
		t.Fatalf("svcB.Get: %v (sessão não sobreviveu no disco)", err)
	}
	pending, ok := findPendingInterrupt(getResp.Session.Events())
	if !ok {
		t.Fatal("findPendingInterrupt não achou o interrupt pendente no histórico recarregado")
	}
	if pending.id != id {
		t.Errorf("pending.id = %q, want %q (o mesmo InterruptID emitido pelo processo A)", pending.id, id)
	}

	rB, err := runner.New(runner.Config{AppName: resumeAppName, Agent: root, SessionService: svcB})
	if err != nil {
		t.Fatalf("runner.New (B): %v", err)
	}
	events, err = runTurn(t, rB, resumeUserID, sessionID, approvalFunctionResponse(pending.id, map[string]any{"decision": "approve", "reason": "confirmado após restart"}))
	if err != nil {
		t.Fatalf("processo B, turno de resume: %v", err)
	}
	result, ok := executeResultFrom(events)
	if !ok {
		t.Fatalf("nenhum ExecuteResult entre %d evento(s) do processo B", len(events))
	}
	if result.Decision != DecisionApprove {
		t.Errorf("Decision = %q, want %q", result.Decision, DecisionApprove)
	}
	if !strings.Contains(result.Detail, "restart issued") {
		t.Errorf("Detail = %q, want it to contain %q", result.Detail, "restart issued")
	}
}
