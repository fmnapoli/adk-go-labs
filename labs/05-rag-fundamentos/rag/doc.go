// Package rag implements the deterministic half of Lab 05: loading the SRE
// corpus and splitting documents into retrievable chunks.
//
// The ADK Go SDK has no vector-store abstraction — no Retriever type, no
// chunking helper, nothing resembling what other agent frameworks call a
// "RAG integration". This package is hand-rolled application code, not a
// thin wrapper over an SDK feature. Everything here is a pure function over
// in-memory strings: no network calls, no embeddings, no vector database.
// That is what makes it unit-testable without a live API key, and it is why
// it is split from the parts of the lab that do call an embeddings API or a
// vector store (see the lab's embed.go, retriever.go and qdrant.go, which
// this package does not depend on and is not depended on by).
//
// Two building blocks live here:
//
//   - LoadCorpus reads the markdown files under labs/05-rag-fundamentos/corpus
//     into Document values.
//   - Chunker (with two implementations, NewFixedSizeChunker and
//     NewSectionChunker) splits a Document into Chunk values, the unit that
//     later gets embedded and indexed.
//
// Both chunkers must be deterministic: chunking the same Document twice
// yields identical chunks in the same order with the same IDs. Ingestion
// re-runs are idempotent only if that holds — a non-deterministic chunker
// would duplicate the collection on every re-ingest.
package rag
