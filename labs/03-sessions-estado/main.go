// Lab 03 — Sessions e estado.
//
// Três ideias, nessa ordem:
//
//  1. Sessão é a memória curta de UMA conversa: uma sequência ordenada de
//     session.Event (prompt, tool call, tool response, resposta final),
//     endereçada por session ID. session.State é o map[string]any que
//     sobrevive ENTRE TURNOS DA MESMA SESSÃO — não sobrevive entre sessões
//     diferentes; conhecimento que atravessa sessões é memória (Lab 04).
//
//  2. Trocar session.Service (InMemoryService <-> session/database, aqui
//     via SQLite) não muda uma linha do agente: as duas implementam a
//     MESMA interface (reference/adk-go/session/service.go:25). Só o valor
//     passado em launcher.Config.SessionService / runner.Config.SessionService
//     muda — ver newSessionService abaixo.
//
//  3. Escrever no state a partir de uma tool NÃO é uma mutação direta.
//     agent.Context.State().Set (reference/adk-go/agent/common_context.go:441)
//     grava o valor em duas frentes: no map ao vivo da sessão (para leituras
//     subsequentes no mesmo turno) e em ctx.Actions().StateDelta — um mapa
//     carregado pelo session.Event que este turno está montando
//     (reference/adk-go/session/session.go:236-238). É esse Event, com o
//     delta anexado, que session.Service.AppendEvent persiste; o backend
//     aplica o delta ao state da sessão como parte de gravar o evento
//     (session/inmemory.go:461-470, session/database aplica o equivalente
//     via transação). Ou seja: o "estado da sessão" não é uma variável que
//     tools mutam livremente — é a soma de todos os StateDelta que os
//     eventos da sessão carregam, na ordem em que aconteceram. Isso é o
//     que torna a sessão inteira substituível (trocar o backend não perde
//     nada) e é a mesma mecânica que sustenta branch isolation (Lab 09) e
//     HITL (Lab 11): tudo é evento + delta.
//
// Backend por variável de ambiente:
//
//	ADK_LAB_SESSION=memory   (default) session.InMemoryService() — morre com o processo
//	ADK_LAB_SESSION=sqlite   session/database.NewSessionService sobre ./data/sessions.db
//
// Dois modos de execução:
//
//	go run ./labs/03-sessions-estado console
//	go run ./labs/03-sessions-estado resume <session-id>
//
// O modo "console" é o launcher padrão dos outros labs: cria UMA sessão nova
// a cada processo (reference/adk-go/cmd/launcher/console/console.go:88-93
// chama sessionService.Create sem SessionID, sempre) e lê turnos de stdin até
// EOF. Serve para provar "dois turnos, mesma sessão, mesmo processo" e
// "matei o processo, uma sessão NOVA não lembra".
//
// O modo "resume" existe porque nenhum launcher do ADK (console, web,
// universal — conferido em reference/adk-go/cmd/launcher/**) aceita um
// session ID por flag. runResume, abaixo, é o mecanismo real: Get-then-Create
// no session.Service diretamente, fora do launcher, para retomar (ou criar)
// uma sessão por um ID escolhido por quem chama. É o único jeito, com a API
// atual, de provar durabilidade entre duas invocações diferentes do binário.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/glebarez/sqlite"
	"google.golang.org/genai"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// dbPath é onde o backend sqlite grava. /data/ já está no .gitignore.
const dbPath = "./data/sessions.db"

// resumeAppName/resumeUserID escopam as sessões criadas pelo modo "resume".
// São diferentes de "console_app"/"console_user" (hardcoded dentro do
// próprio console launcher) de propósito: os dois modos nunca deveriam achar
// a sessão um do outro por acidente.
const (
	resumeAppName = "sessions_lab_resume"
	resumeUserID  = "sre_user"
)

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	svc, err := newSessionService()
	if err != nil {
		log.Fatalf("failed to create session service: %v", err)
	}

	recordTool, err := functiontool.New(functiontool.Config{
		Name: "record_incident",
		Description: "Records that an incident (service + severity) was reported in this conversation, " +
			"so later turns — and, with a persistent session backend, later processes resuming the same " +
			"session — can recall it.",
	}, func(cctx agent.Context, args RecordIncidentArgs) (RecordIncidentResult, error) {
		raw, err := cctx.State().Get(stateKeyIncidents)
		if err != nil && !errors.Is(err, session.ErrStateKeyNotExist) {
			return RecordIncidentResult{}, fmt.Errorf("read %s from state: %w", stateKeyIncidents, err)
		}
		updated, err := appendIncident(raw, args.Service, args.Severity)
		if err != nil {
			return RecordIncidentResult{}, err
		}
		if err := cctx.State().Set(stateKeyIncidents, updated); err != nil {
			return RecordIncidentResult{}, fmt.Errorf("write %s to state: %w", stateKeyIncidents, err)
		}
		return RecordIncidentResult{
			Service:   args.Service,
			Severity:  args.Severity,
			TotalSeen: len(updated),
		}, nil
	})
	if err != nil {
		log.Fatalf("failed to create record_incident tool: %v", err)
	}

	// {incidents_seen?} resolve contra o session state em runtime (Lab 02).
	// O "?" é obrigatório: numa sessão nova a chave ainda não existe, e sem
	// "?" o agente falha em vez de tratar como lista vazia (exercício 1).
	a, err := llmagent.New(llmagent.Config{
		Name:        "incident_recorder",
		Model:       model,
		Description: "Tracks SRE incidents reported during a conversation and recalls them on request.",
		Instruction: "You are an SRE assistant that tracks incidents reported during this conversation. " +
			"Whenever the user reports an incident, call record_incident with the service name and the " +
			"severity (SEV1, SEV2, SEV3 or SEV4). " +
			"When asked what incidents you have seen in this conversation, answer using ONLY the list " +
			"below — never invent one that is not in it, and never claim you have seen none if the list " +
			"is non-empty. " +
			"Incidents recorded so far in this conversation: {incidents_seen?}. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{recordTool},
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "resume" {
		runResume(ctx, svc, a, os.Args[2:])
		return
	}

	config := &launcher.Config{SessionService: svc, AgentLoader: agent.NewSingleLoader(a)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// newSessionService escolhe o backend por ADK_LAB_SESSION. As duas branches
// devolvem um session.Service — a mesma interface — e nada além deste
// função sabe qual das duas está em uso.
func newSessionService() (session.Service, error) {
	switch backend := os.Getenv("ADK_LAB_SESSION"); backend {
	case "", "memory":
		return session.InMemoryService(), nil
	case "sqlite":
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", filepath.Dir(dbPath), err)
		}
		// database.NewSessionService é genérico sobre gorm.Dialector — troca
		// só desta linha por gorm.io/driver/postgres.Open(dsn) faz o mesmo
		// código falar com Postgres (exercício 4).
		//
		// O Logger silencioso é só higiene de output: o GORM, no default,
		// loga em Error todo "record not found" — inclusive os lookups
		// esperados de app_states/user_states numa sessão nova, que não são
		// o que este lab ensina (isso é state POR SESSÃO; state de
		// app/usuário existe mas é assunto de outro dia). Sem isso, cada
		// turno na sqlite polui o console com ruído que não tem nada a ver
		// com a conversa.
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

// runResume é o mecanismo real de "retomar uma sessão pelo ID" — o que
// nenhum launcher do ADK oferece por flag (ver o comentário de topo do
// arquivo). Ele resolve a sessão com Get; se não existir ainda (qualquer
// erro de Get conta como "não existe" — nem InMemoryService nem
// session/database expõem um sentinel exportado comparável nos dois
// backends), cria com esse mesmo ID via CreateRequest.SessionID
// (session/service.go:46-48). Dali em diante fala com runner.Run como
// qualquer launcher falaria — não há nada launcher-specific na durabilidade
// em si, só no fato de que é preciso este pedaço de código para escolher o
// ID.
func runResume(ctx context.Context, svc session.Service, root agent.Agent, args []string) {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./labs/03-sessions-estado resume <session-id>")
		os.Exit(1)
	}
	sessionID := args[0]

	if getResp, err := svc.Get(ctx, &session.GetRequest{
		AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
	}); err == nil {
		fmt.Printf("sessão %q retomada — %d evento(s) já gravado(s)\n", sessionID, getResp.Session.Events().Len())
	} else {
		if _, err := svc.Create(ctx, &session.CreateRequest{
			AppName: resumeAppName, UserID: resumeUserID, SessionID: sessionID,
		}); err != nil {
			log.Fatalf("failed to create session %q: %v", sessionID, err)
		}
		fmt.Printf("sessão %q criada (não existia)\n", sessionID)
	}

	r, err := runner.New(runner.Config{AppName: resumeAppName, Agent: root, SessionService: svc})
	if err != nil {
		log.Fatalf("failed to create runner: %v", err)
	}

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fmt.Printf("\nUser -> %s\nAgent -> ", line)
		userMsg := genai.NewContentFromText(line, genai.RoleUser)
		for event, err := range r.Run(ctx, resumeUserID, sessionID, userMsg, agent.RunConfig{}) {
			if err != nil {
				fmt.Fprintf(os.Stderr, "\nAGENT_ERROR: %v\n", err)
				continue
			}
			if event.Content == nil {
				continue
			}
			for _, p := range event.Content.Parts {
				fmt.Print(p.Text)
			}
		}
		fmt.Println()
	}
}
