package main

import (
	"context"
	"fmt"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
)

// PastIncident é um incidente já resolvido, fictício, que vira memória de
// longo prazo. Os quatro campos são o que o LLM lê de volta — por isso estão
// em inglês (mesma convenção do Lab 01: fixture data em inglês, prosa
// didática em pt-BR).
type PastIncident struct {
	Service    string
	Severity   string
	Summary    string
	Resolution string
}

// pastIncidents é o histórico fictício deste lab. Dois pares de propósito:
//
//   - checkout-api aparece duas vezes (SEV2 latência/pool de conexão, SEV1
//     deploy quebrado) e auth-gateway aparece duas vezes (SEV2 Redis cheio,
//     SEV3 certificado expirado) — mesmo serviço, resoluções diferentes, para
//     que uma busca por "checkout-api" tenha mais de um resultado para
//     desambiguar (exercício 1).
//   - Nenhum Summary/Resolution usa as palavras "latency" ou "p99" — de
//     propósito. checkout-api#0 descreve o mesmo sintoma ("response times
//     climbed", "connection pool exhausted") com outro vocabulário. Isso é o
//     que faz o exercício 3 reproduzir de verdade: uma pergunta sobre "p99
//     alto" não compartilha nenhuma palavra com o evento que a resolveria.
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

// incidentToSession cria uma sessão sintética de duas voltas (usuário relata
// o incidente, agente descreve a resolução) pronta para
// memory.Service.AddSessionToMemory. Não passa por nenhum agente/LLM — é
// dado histórico fabricado diretamente via session.Service, exatamente como
// createPreviousSessionWithHistory em
// reference/adk-go/examples/tools/loadmemory/main.go faz.
//
// session.NewEvent exige ctx como primeiro argumento desde o v2.0
// (reference/adk-go/README-v2.md) — o motivo é que o event ID e o timestamp
// vêm de providers instaláveis no context (platform.WithTimeProvider /
// WithUUIDProvider), não de um relógio/UUID global.
func incidentToSession(ctx context.Context, svc session.Service, appName, userID string, inc PastIncident) (session.Session, error) {
	resp, err := svc.Create(ctx, &session.CreateRequest{
		AppName: appName,
		UserID:  userID,
	})
	if err != nil {
		return nil, fmt.Errorf("create session for incident %s/%s: %w", inc.Service, inc.Severity, err)
	}
	s := resp.Session

	invocationID := fmt.Sprintf("seed-%s-%s", inc.Service, inc.Severity)

	turns := []struct {
		author  string
		content string
	}{
		{genai.RoleUser, fmt.Sprintf("%s is having a %s incident: %s", inc.Service, inc.Severity, inc.Summary)},
		{genai.RoleModel, fmt.Sprintf("Resolution for %s: %s", inc.Service, inc.Resolution)},
	}

	for _, t := range turns {
		ev := session.NewEvent(ctx, invocationID)
		ev.Author = t.author
		ev.LLMResponse = model.LLMResponse{
			Content: genai.NewContentFromText(t.content, genai.Role(t.author)),
		}
		if err := svc.AppendEvent(ctx, s, ev); err != nil {
			return nil, fmt.Errorf("append event (author=%s) for incident %s/%s: %w", t.author, inc.Service, inc.Severity, err)
		}
	}

	return s, nil
}
