// Exercício 2 do Lab 04 — trocar loadmemorytool por preloadmemorytool.
//
// Este arquivo é AUTOCONTIDO de propósito (repete PastIncident,
// pastIncidents e incidentToSession do lab principal em vez de importá-los —
// labs/04-memoria-longo-prazo é package main, não uma lib, e a duplicação
// aqui é intencional: cada solucao/*/main.go deste repo roda standalone).
//
// A única diferença real em relação a ../../main.go é a tool: em vez de
// loadmemorytool.New() (o modelo decide chamar), este agente usa
// preloadmemorytool.New() (busca automática, com a query do turno atual,
// antes do modelo ver o prompt — reference/adk-go/tool/preloadmemorytool/
// tool.go:50,74-98). Não há tool call visível nos eventos: o resultado da
// busca já chega embutido nas instruções do request
// (utils.AppendInstructions dentro de ProcessRequest).
//
//	go run ./labs/04-memoria-longo-prazo/solucao/exercicio-2-preload console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/preloadmemorytool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// Ver o comentário do mesmo par de constantes em ../../main.go: o console
// launcher fixa esses valores internamente
// (reference/adk-go/cmd/launcher/console/console.go:87) — semear a memória
// sob qualquer outro par faz a busca rodar contra uma memória vazia.
const (
	appName = "console_app"
	userID  = "console_user"
)

// PastIncident, pastIncidents e incidentToSession são cópias exatas de
// ../../seed.go — ver o fixture original para os comentários sobre por que
// os serviços se repetem e por que "latency"/"p99" não aparecem nos textos.
type PastIncident struct {
	Service    string
	Severity   string
	Summary    string
	Resolution string
}

var pastIncidents = []PastIncident{
	{
		Service:  "checkout-api",
		Severity: "SEV2",
		Summary: "checkout-api response times climbed past 4 seconds during a flash sale " +
			"because the database connection pool was exhausted.",
		Resolution: "Raised the database connection pool size from 50 to 200 and added a " +
			"circuit breaker in front of the payment gateway client.",
	},
	{
		Service:  "checkout-api",
		Severity: "SEV1",
		Summary: "checkout-api returned HTTP 500 for every request after a deploy introduced " +
			"a nil pointer in the pricing calculator.",
		Resolution: "Rolled back the deploy to the previous stable revision and added a " +
			"regression test covering the nil pricing case.",
	},
	{
		Service:  "auth-gateway",
		Severity: "SEV2",
		Summary: "auth-gateway login attempts failed intermittently because the Redis " +
			"session store hit its configured memory ceiling.",
		Resolution: "Increased the Redis maxmemory limit and switched the eviction policy " +
			"to allkeys-lru.",
	},
	{
		Service:  "auth-gateway",
		Severity: "SEV3",
		Summary: "auth-gateway token refresh calls slowed down after a certificate rotation " +
			"left an expired certificate cached on some pods.",
		Resolution: "Restarted the auth-gateway pods so every replica reloaded the freshly " +
			"rotated certificate.",
	},
	{
		Service:  "billing-worker",
		Severity: "SEV2",
		Summary: "billing-worker stopped draining the invoice queue because one poison " +
			"message triggered an infinite retry loop.",
		Resolution: "Moved the poison message to a dead-letter queue and capped consumer " +
			"retries at five attempts.",
	},
	{
		Service:  "search-index",
		Severity: "SEV3",
		Summary: "search-index served stale results because the nightly Elasticsearch " +
			"reindex job failed silently at sixty percent completion.",
		Resolution: "Reran the reindex job, added an alert on job completion status, and " +
			"validated the document count against the source table.",
	},
	{
		Service:  "notification-service",
		Severity: "SEV4",
		Summary: "notification-service sent duplicate emails to a subset of users because " +
			"of a race condition in the idempotency key check.",
		Resolution: "Added a unique database constraint on the idempotency key so duplicate " +
			"sends fail immediately instead of racing.",
	},
}

func incidentToSession(ctx context.Context, svc session.Service, appName, userID string, inc PastIncident) (session.Session, error) {
	resp, err := svc.Create(ctx, &session.CreateRequest{AppName: appName, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("create session for incident %s/%s: %w", inc.Service, inc.Severity, err)
	}
	s := resp.Session

	invocationID := fmt.Sprintf("seed-%s-%s", inc.Service, inc.Severity)
	turns := []struct{ author, content string }{
		{genai.RoleUser, fmt.Sprintf("%s is having a %s incident: %s", inc.Service, inc.Severity, inc.Summary)},
		{genai.RoleModel, fmt.Sprintf("Resolution for %s: %s", inc.Service, inc.Resolution)},
	}
	for _, t := range turns {
		ev := session.NewEvent(ctx, invocationID)
		ev.Author = t.author
		ev.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText(t.content, genai.Role(t.author))}
		if err := svc.AppendEvent(ctx, s, ev); err != nil {
			return nil, fmt.Errorf("append event (author=%s) for incident %s/%s: %w", t.author, inc.Service, inc.Severity, err)
		}
	}
	return s, nil
}

func main() {
	ctx := context.Background()
	llmModel := labkit.MustModel(ctx)

	sessionSvc := session.InMemoryService()
	memorySvc := memory.InMemoryService()

	for _, inc := range pastIncidents {
		s, err := incidentToSession(ctx, sessionSvc, appName, userID, inc)
		if err != nil {
			log.Fatalf("failed to seed memory: %v", err)
		}
		if err := memorySvc.AddSessionToMemory(ctx, s); err != nil {
			log.Fatalf("failed to seed memory: %v", err)
		}
	}

	// preloadmemorytool.New() devolve *preloadMemoryTool — tipo NÃO
	// exportado (reference/adk-go/tool/preloadmemorytool/tool.go:44,50). O
	// mesmo raciocínio de ../../main.go vale aqui: o VALOR satisfaz
	// tool.Tool mesmo sem o tipo concreto ser exportável por fora do
	// pacote, e o exemplo oficial confirma o uso direto em []tool.Tool
	// (reference/adk-go/examples/tools/loadmemory/main.go:59-62).
	a, err := llmagent.New(llmagent.Config{
		Name:        "incident_advisor_preload",
		Model:       llmModel,
		Description: "SRE assistant that has past incidents preloaded into context on every turn.",
		Instruction: "You are an SRE assistant. Relevant past incidents may already be preloaded " +
			"into your context for this turn. If they are, your answer MUST include the specific fix " +
			"that was applied last time — not just a description of the symptom. " +
			"If nothing relevant was preloaded, say so explicitly instead of guessing. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{preloadmemorytool.New()},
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
