// Lab 04 — Memória de longo prazo.
//
// Sessão (Lab 03) morre com a conversa: session.State é o que sobrevive
// ENTRE TURNOS da mesma sessão, mas uma sessão nova não enxerga nada da
// anterior. Memória é o oposto — conhecimento que atravessa sessões,
// inclusive processos diferentes. memory.Service (reference/adk-go/memory/
// service.go:31) é uma interface de só duas operações:
//
//   - AddSessionToMemory(ctx, session.Session) — ingere uma sessão INTEIRA
//     (todos os eventos com conteúdo de texto) para dentro da memória;
//   - SearchMemory(ctx, *SearchRequest) ([]memory.Entry, error) — busca por
//     texto, escopada por AppName+UserID.
//
// Este lab semeia a memória com um histórico fictício de incidentes já
// resolvidos (seed.go) e usa loadmemorytool — uma tool comum que o MODELO
// decide chamar — para consultar esse histórico antes de opinar sobre um
// incidente novo.
//
//	go run ./labs/04-memoria-longo-prazo console
//
// Pergunta para experimentar (a resposta deve citar uma Resolution que só
// existe em seed.go — prova de que a memória foi consultada, não inventada):
//
//	o checkout-api está com latência alta de novo. já vimos isso antes?
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/loadmemorytool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// appName/userID têm de ser EXATAMENTE os que o console launcher usa para a
// sessão real, não um nome à nossa escolha: AddSessionToMemory e
// SearchMemory só enxergam memórias sob o mesmo par (AppName, UserID)
// (memory/inmemory.go:90-93,112-115), e o console launcher não aceita esse
// par por flag — ele os fixa internamente
// (reference/adk-go/cmd/launcher/console/console.go:87: `userID, appName :=
// "console_user", "console_app"`). Semear a memória sob qualquer outro par
// (o exemplo oficial usa "test_user"/"memory_app", mas ele roda um
// runner.New próprio, não o console launcher) faz load_memory rodar contra
// uma memória vazia sem erro nenhum — troubleshooting real deste lab.
const (
	appName = "console_app"
	userID  = "console_user"
)

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx) // .env + gemini.NewModel — ver Lab 00

	sessionSvc := session.InMemoryService()
	memorySvc := memory.InMemoryService()

	if err := seedMemory(ctx, sessionSvc, memorySvc); err != nil {
		log.Fatalf("failed to seed memory: %v", err)
	}

	// loadmemorytool.New() devolve toolinternal.FunctionTool — um tipo
	// INTERNO (reference/adk-go/tool/loadmemorytool/tool.go:42). Isso parece
	// um bloqueio, mas não é: o valor devolvido satisfaz a interface pública
	// tool.Tool (Name/Description/IsLongRunning), e é assim que o próprio
	// exemplo oficial o usa — direto em []tool.Tool, sem cast nenhum
	// (reference/adk-go/examples/tools/loadmemory/main.go:59-62). O tipo
	// concreto ser não-exportado não impede o VALOR de circular por uma
	// interface exportada; é um padrão comum em Go para expor um construtor
	// sem expor o tipo que ele constrói.
	a, err := llmagent.New(llmagent.Config{
		Name:        "incident_advisor",
		Model:       model,
		Description: "SRE assistant that recalls past incidents before advising on a new one.",
		Instruction: "You are an SRE assistant. Before giving an opinion about a new incident, " +
			"ALWAYS call load_memory with a query built from the service name and the symptom the " +
			"user described, to check whether a similar incident happened before. " +
			"If load_memory returns relevant memories, your answer MUST include the specific fix that " +
			"was applied last time (the concrete action, e.g. what was changed, restarted, resized, " +
			"or reconfigured) — not just a description of the symptom or the cause. " +
			"If it returns nothing relevant, say so explicitly instead of guessing. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{loadmemorytool.New()},
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	config := &launcher.Config{
		SessionService: sessionSvc,
		MemoryService:  memorySvc,
		AgentLoader:    agent.NewSingleLoader(a),
	}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// seedMemory materializa cada PastIncident como uma sessão sintética
// (incidentToSession, seed.go) e a ingere na memória com
// AddSessionToMemory. Isso tem de rodar ANTES de qualquer turno real: a
// tool load_memory só enxerga o que já foi ingerido no momento em que é
// chamada — semear depois do primeiro turno é o troubleshooting mais comum
// deste lab (memória "vazia" mesmo com o serviço certo no fixture).
func seedMemory(ctx context.Context, sessionSvc session.Service, memorySvc memory.Service) error {
	for _, inc := range pastIncidents {
		s, err := incidentToSession(ctx, sessionSvc, appName, userID, inc)
		if err != nil {
			return fmt.Errorf("build synthetic session for %s/%s: %w", inc.Service, inc.Severity, err)
		}
		if err := memorySvc.AddSessionToMemory(ctx, s); err != nil {
			return fmt.Errorf("add session to memory for %s/%s: %w", inc.Service, inc.Severity, err)
		}
	}
	return nil
}
