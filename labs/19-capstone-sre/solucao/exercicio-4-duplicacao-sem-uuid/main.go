// Exercício 4 (quebrado de propósito) — reingestão sem ID determinístico.
//
// closeloop.go's reingestPostmortem (../../closeloop.go) is idempotent
// because rag.QdrantStore/HybridStore.Ingest derives each point's ID from
// Chunk.ID via UUIDv5 (rag/qdrant.go's chunkPointID, labs/05-rag-fundamentos)
// — same input, same output, always, so re-ingesting the SAME postmortem
// UPDATES the existing point instead of creating a new one. This program
// removes exactly that one guarantee and nothing else: it upserts the
// SAME chunk text, into the SAME collection, on every run — but derives
// the point ID from uuid.New() (random, v4) instead of uuid.NewSHA1 over a
// stable input. There is no other difference from what closeLoopNode does
// in production.
//
// Run it two or three times in a row and watch the count grow:
//
//	go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
//	go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
//	go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
//
// Each run embeds the SAME text again (a real, paid embedding call — this
// program does not cache it) and prints the point count for this exercise's
// fixed docID before and after its own upsert. See ../README.md for a real
// transcript.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"

	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	collectionName = "adk_labs_19_broken_dedup"
	embeddingDims  = 768
	docID          = "postmortem-exercicio-4-fixo" // deliberately the SAME every run
)

// fixedText is the SAME postmortem text on every run, on purpose — the
// point of this exercise is that identical CONTENT still duplicates when
// the point ID is not derived from it.
const fixedText = `Postmortem: Exercício 4 — reingestão sem ID determinístico
Severity: SEV4
Service: exercicio-4

Summary
Este é um texto fixo, reingerido sem UUIDv5 sobre um identificador estável.
Cada execução deste programa gera um uuid.New() (aleatório) novo para o
mesmo conteúdo, então cada execução cria um PONTO NOVO em vez de atualizar
o ponto existente.`

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, rag.DefaultEmbeddingModel, embeddingDims)
	if err != nil {
		log.Fatalf("build embedder: %v", err)
	}

	client, err := newQdrantClient()
	if err != nil {
		log.Fatalf("connect to qdrant: %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			log.Printf("close qdrant client: %v", err)
		}
	}()

	if err := ensureCollection(ctx, client); err != nil {
		log.Fatalf("Qdrant não respondeu (rode `make infra-up`): %v", err)
	}

	before, err := countByDocID(ctx, client)
	if err != nil {
		log.Fatalf("count before: %v", err)
	}
	fmt.Printf("pontos com doc_id=%q ANTES desta execução: %d\n", docID, before)

	vecs, err := embedder.EmbedDocuments(ctx, []string{fixedText})
	if err != nil {
		log.Fatalf("embed: %v", err)
	}

	// THE BUG, isolated to this one line: a fresh random UUID every call,
	// not uuid.NewSHA1(namespace, []byte(stableID)) — compare
	// ../../../05-rag-fundamentos/rag/qdrant.go's chunkPointID.
	pointID := uuid.New().String()

	_, err = client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collectionName,
		Points: []*qdrant.PointStruct{{
			Id:      qdrant.NewID(pointID),
			Vectors: qdrant.NewVectorsDense(vecs[0]),
			Payload: map[string]*qdrant.Value{
				"doc_id": qdrant.NewValueString(docID),
				"title":  qdrant.NewValueString("Exercício 4 — reingestão sem ID determinístico"),
				"text":   qdrant.NewValueString(fixedText),
			},
		}},
	})
	if err != nil {
		log.Fatalf("upsert: %v", err)
	}
	fmt.Printf("upsert ok: point id=%s (aleatório, uuid.New()) — NÃO derivado do conteúdo\n", pointID)

	after, err := countByDocID(ctx, client)
	if err != nil {
		log.Fatalf("count after: %v", err)
	}
	fmt.Printf("pontos com doc_id=%q DEPOIS desta execução: %d\n", docID, after)

	if after == before+1 {
		fmt.Println("DUPLICOU: o mesmo conteúdo, reingerido, virou um ponto A MAIS — rode de novo para ver crescer.")
	}
}

func newQdrantClient() (*qdrant.Client, error) {
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		addr = "localhost:6334"
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("parse QDRANT_URL %q: %w", addr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("parse QDRANT_URL port %q: %w", addr, err)
	}
	return qdrant.NewClient(&qdrant.Config{Host: host, Port: port, APIKey: os.Getenv("QDRANT_API_KEY")})
}

func ensureCollection(ctx context.Context, client *qdrant.Client) error {
	exists, err := client.CollectionExists(ctx, collectionName)
	if err != nil {
		return fmt.Errorf("check collection exists: %w", err)
	}
	if exists {
		return nil
	}
	return client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: collectionName,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     embeddingDims,
			Distance: qdrant.Distance_Cosine,
		}),
	})
}

func countByDocID(ctx context.Context, client *qdrant.Client) (uint64, error) {
	return client.Count(ctx, &qdrant.CountPoints{
		CollectionName: collectionName,
		Filter:         &qdrant.Filter{Must: []*qdrant.Condition{qdrant.NewMatch("doc_id", docID)}},
	})
}
