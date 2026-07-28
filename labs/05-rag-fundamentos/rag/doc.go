// Package rag is the hand-rolled RAG pipeline for Lab 05.
//
// The ADK Go SDK has no vector-store abstraction — no Retriever type, no
// chunking helper, nothing resembling what other agent frameworks call a
// "RAG integration". Everything here is application code the lab owns, not a
// thin wrapper over an SDK feature.
//
// The package has two halves, kept in separate files for the same reason
// they'd be separate packages if that weren't overkill for a lab: one half
// is pure functions over in-memory strings (chunk.go, corpus.go) — no
// network calls, no embeddings, no vector database, unit-testable without a
// live API key. The other half talks to the world (embed.go, an embeddings
// API; qdrant.go, a vector database) and is exercised by RetrieverContract
// in retriever_test.go rather than by asserting on live network responses.
//
//   - LoadCorpus reads the markdown files under labs/05-rag-fundamentos/corpus
//     into Document values.
//   - Chunker (with two implementations, NewFixedSizeChunker and
//     NewSectionChunker) splits a Document into Chunk values, the unit that
//     later gets embedded and indexed.
//   - Embedder (NewGeminiEmbedder) turns Chunk text and queries into vectors.
//   - Retriever and Ingester are the interfaces the rest of the lab depends
//     on; sliceRetriever (in-memory) and QdrantStore (backed by a real
//     Qdrant) both implement Retriever, and QdrantStore also implements
//     Ingester.
//
// Both chunkers must be deterministic: chunking the same Document twice
// yields identical chunks in the same order with the same IDs. Ingestion
// re-runs are idempotent only if that holds, and only because QdrantStore
// derives each point's ID deterministically from Chunk.ID in turn (see
// chunkPointID in qdrant.go) — a non-deterministic chunker would duplicate
// the collection on every re-ingest regardless.
package rag
