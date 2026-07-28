//go:build integration

// Exercício 4 (quebrado de propósito) — golden set enviesado.
//
// O golden set real do lab (../../golden.go) tem cada RelevantIDs derivado
// de LER o corpus. Este arquivo faz exatamente o que o README pede para o
// aluno detectar: constrói um segundo golden set, sobre as MESMAS perguntas,
// mas com RelevantIDs escritos perguntando ao retriever atual o que ELE acha
// relevante — buildBiasedGoldenSet, abaixo, é literalmente "rode
// Retrieve(query, 1) e grave o top-1 como a resposta certa".
//
// O resultado não é sutil: rodado contra o MESMO retriever que o produziu,
// esse golden set enviesado sempre acerta hit@k=1.0 e MRR=1.0 — não porque o
// retriever seja perfeito, mas porque a "resposta certa" de cada caso É a
// resposta que esse retriever já dava. A métrica para de medir "o retriever
// está certo?" e passa a medir "o retriever concorda consigo mesmo?", que é
// tautologicamente sempre verdadeiro. TestBiasedGoldenSetIsTautologicallyPerfect,
// abaixo, prova isso rodando de verdade contra o Qdrant — não é uma alegação,
// é o resultado observado.
//
// package main (não um pacote de biblioteca) e as MESMAS 8 perguntas
// "dense-wins" de ../../golden.go, copiadas aqui de propósito: este arquivo
// não pode importar golden.go's goldenCases (não exportado, e mesmo se
// fosse, é outro "package main" — um binário Go não importa outro). A
// duplicação é intencional e aprovada para tudo em solucao/, pelo mesmo
// motivo que labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/main.go
// copia o main.go do Lab 05 quase byte a byte.
package main

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	// denseCollectionName is the SAME collection labs/12-rag-hibrido-avaliacao's
	// "ingest" subcommand populates — this exercise reads from it rather than
	// ingesting its own copy, exactly like eval_test.go does for the real
	// golden set.
	denseCollectionName = "adk_labs_12_dense"
	embeddingDims       = 768
)

// honestSample is a copy of 8 of ../../golden.go's real, corpus-derived
// cases — enough to make the comparison below convincing without
// duplicating the entire 18-case set. Every RelevantIDs entry here was
// written by reading labs/05-rag-fundamentos/corpus, the same way the full
// golden set was.
func honestSample() []rag.GoldenCase {
	return []rag.GoldenCase{
		{
			Query:       "why did logins start failing right after a security key changed upstream?",
			RelevantIDs: []string{"postmortem-2026-03-auth-outage#2", "postmortem-2026-03-auth-outage#4"},
		},
		{
			Query:       "our checkout page just hangs forever during a big promotional push, what should I do?",
			RelevantIDs: []string{"runbook-checkout-latency#3", "runbook-checkout-latency#1"},
		},
		{
			Query:       "search results are outdated for a while after a product changes",
			RelevantIDs: []string{"runbook-kafka-consumer-lag#1"},
		},
		{
			Query:       "why do some auth-gateway pods still present an old TLS certificate after cert-manager rotated it?",
			RelevantIDs: []string{"runbook-certificate-rotation#4", "runbook-certificate-rotation#2"},
		},
		{
			Query:       "checkout-api started crashing with a nil pointer panic right after a deploy, what caused it?",
			RelevantIDs: []string{"postmortem-2026-05-checkout-deploy#2", "postmortem-2026-05-checkout-deploy#4"},
		},
		{
			Query:       "our search index is falling behind after a huge batch of catalog updates from one seller",
			RelevantIDs: []string{"runbook-kafka-consumer-lag#2", "runbook-kafka-consumer-lag#3"},
		},
		{
			Query:       "users got logged out and couldn't sign back in for almost an hour",
			RelevantIDs: []string{"postmortem-2026-03-auth-outage#1", "postmortem-2026-03-auth-outage#0"},
		},
		{
			Query:       "a checkout release caused every single transaction to fail immediately, not just some of them",
			RelevantIDs: []string{"postmortem-2026-05-checkout-deploy#1"},
		},
	}
}

// buildBiasedGoldenSet is THE BUG this exercise exists to teach: instead of
// reading the corpus for the right answer, it asks the retriever itself and
// writes down whatever it says as if it were ground truth. cases supplies
// the queries (reused from honestSample, so both golden sets ask the exact
// same questions); its RelevantIDs are ignored.
func buildBiasedGoldenSet(ctx context.Context, r rag.Retriever, cases []rag.GoldenCase) ([]rag.GoldenCase, error) {
	biased := make([]rag.GoldenCase, 0, len(cases))
	for _, c := range cases {
		results, err := r.Retrieve(ctx, c.Query, 1)
		if err != nil {
			return nil, fmt.Errorf("retrieve %q: %w", c.Query, err)
		}
		if len(results) == 0 {
			continue
		}
		// The retriever's own top-1 becomes "the right answer" — this line
		// is the entire bug.
		biased = append(biased, rag.GoldenCase{Query: c.Query, RelevantIDs: []string{results[0].Chunk.ID}})
	}
	return biased, nil
}

// TestBiasedGoldenSetIsTautologicallyPerfect ingests nothing new — it reads
// from the collection labs/12-rag-hibrido-avaliacao's "ingest" subcommand
// already populated (run that first; see this directory's section in
// ../README.md). It builds the biased golden set from the CURRENT dense
// retriever, evaluates that SAME retriever against both golden sets, and
// asserts what must be true of the biased one BY CONSTRUCTION: hit@3 and
// MRR are exactly 1.0, every time, regardless of whether the retriever is
// actually any good. The honest set's numbers are only logged, not
// asserted — they are whatever real retrieval quality happens to measure,
// which is the entire point: unlike the biased set, they are allowed to be
// less than perfect.
func TestBiasedGoldenSetIsTautologicallyPerfect(t *testing.T) {
	if os.Getenv("QDRANT_URL") == "" {
		t.Skip("QDRANT_URL not set; run `make infra-up` and `go run ./labs/12-rag-hibrido-avaliacao ingest` first")
	}
	if err := labkit.LoadEnv(); err != nil {
		t.Fatalf("load .env: %v", err)
	}
	ctx := context.Background()

	embedder, err := rag.NewGeminiEmbedder(ctx, rag.DefaultEmbeddingModel, embeddingDims)
	if err != nil {
		t.Fatalf("build embedder: %v", err)
	}

	addr := os.Getenv("QDRANT_URL")
	dense, err := rag.NewQdrantStore(ctx, rag.QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: denseCollectionName,
	}, embedder)
	if err != nil {
		t.Fatalf("build dense store: %v", err)
	}
	t.Cleanup(func() {
		if err := dense.Close(); err != nil {
			t.Logf("close dense store: %v", err)
		}
	})

	honest := honestSample()
	biased, err := buildBiasedGoldenSet(ctx, dense, honest)
	if err != nil {
		t.Fatalf("buildBiasedGoldenSet: %v (did you run `go run ./labs/12-rag-hibrido-avaliacao ingest`?)", err)
	}

	honestMetrics, err := rag.Evaluate(ctx, dense, honest, 3)
	if err != nil {
		t.Fatalf("Evaluate(honest): %v", err)
	}
	biasedMetrics, err := rag.Evaluate(ctx, dense, biased, 3)
	if err != nil {
		t.Fatalf("Evaluate(biased): %v", err)
	}

	t.Logf("honest golden set (RelevantIDs read from the corpus):        hit@3=%.3f MRR=%.3f (N=%d)",
		honestMetrics.HitRateAtK, honestMetrics.MRR, honestMetrics.N)
	t.Logf("biased golden set (RelevantIDs = the retriever's own top-1): hit@3=%.3f MRR=%.3f (N=%d)",
		biasedMetrics.HitRateAtK, biasedMetrics.MRR, biasedMetrics.N)

	if biasedMetrics.HitRateAtK != 1.0 {
		t.Errorf("biased hit@3 = %v, want exactly 1.0 — by construction, the retriever's own top-1 "+
			"answer must always match what buildBiasedGoldenSet recorded as correct", biasedMetrics.HitRateAtK)
	}
	if biasedMetrics.MRR != 1.0 {
		t.Errorf("biased MRR = %v, want exactly 1.0 — same reason: the recorded answer is always rank 1",
			biasedMetrics.MRR)
	}
}
