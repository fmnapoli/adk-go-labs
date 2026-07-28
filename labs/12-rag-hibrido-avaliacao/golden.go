// Lab 12 — golden set.
//
// goldenCases is the answer key Evaluate (rag/eval.go, Lab 12 parte A)
// scores every retriever configuration against. Every RelevantIDs entry
// below was written by READING the corpus files under
// labs/05-rag-fundamentos/corpus — never by running a retriever and
// recording whatever it happened to return. That distinction is the whole
// point of Exercício 4 (see the README): a golden set whose answer key comes
// from the system under test cannot detect that system being wrong, because
// wrong is exactly what it was calibrated to call correct.
//
// Chunk ID assumption: every ID below is "<DocID>#<index>" as produced by
// rag.NewSectionChunker(sectionChunkerMaxRunes) — the SAME chunker and the
// SAME maxRunes this lab's main.go uses for ingest (see sectionChunkerMaxRunes
// in main.go). That chunker splits each of the six corpus documents into
// exactly six chunks, in this fixed order:
//
//	#0  the text before the first heading (title + the one-paragraph
//	    "Service/Region/Severity" summary)
//	#1  Symptoms
//	#2  Diagnosis
//	#3  Mitigation
//	#4  Root cause
//	#5  Follow-up
//
// Changing the chunker (fixed-size instead of section) or maxRunes changes
// every chunk ID silently — the corpus still loads, ingest still succeeds,
// and every case below simply stops matching, which reads as "every
// configuration scores near zero" rather than as the configuration error it
// actually is. eval_test.go's TestEval_Configurations ingests with THIS
// package's chunker/maxRunes specifically so that can't happen silently in
// this lab; see its comment for the cross-check.
package main

import "github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"

// goldenCases returns the lab's golden set: 18 cases over the 6-document,
// 36-chunk corpus, deliberately covering three failure modes side by side
// (see the README's Teoria section for why each matters):
//
//   - "dense wins" cases (prefix d*): the query paraphrases the relevant
//     chunk in different words — no shared vocabulary a keyword/BM25 match
//     could latch onto, only shared MEANING. Embedding similarity is built
//     for exactly this; sparse search is not.
//   - "sparse wins" cases (prefix s*): the query names an exact identifier —
//     a metric name, an env var, an HTTP status code, a percentage — that
//     dense embeddings routinely blur across nearby-but-wrong chunks, while
//     an exact token match cannot.
//   - the trap pair (prefix t*): runbook-checkout-latency.md and
//     runbook-postgres-connection-pool.md share vocabulary (PgBouncer-
//     adjacent terms, pg_stat_activity, "connection pool") but prescribe
//     OPPOSITE mitigations — raise the pool ceiling 50→200 for a traffic
//     surge, versus explicitly do NOT raise it (fix a tx.Rollback() leak
//     instead) for a leak. A retriever that matches on shared vocabulary
//     alone, ignoring which specific symptom the query describes, returns
//     the wrong runbook here even though it "found something about
//     connection pools" — see Critérios de sucesso for pointing at exactly
//     this pair as required output of running the lab.
func goldenCases() []rag.GoldenCase {
	return []rag.GoldenCase{
		// --- dense wins: paraphrase / different vocabulary ---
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

		// --- sparse wins: exact identifier, flag name, or number ---
		{
			Query:       "what is DB_POOL_MAX_CONNS set to by default?",
			RelevantIDs: []string{"runbook-checkout-latency#3", "runbook-checkout-latency#4"},
		},
		{
			Query:       "what does pgbouncer_pools_cl_waiting measure?",
			RelevantIDs: []string{"runbook-postgres-connection-pool#1"},
		},
		{
			Query:       "explain auth_gateway_jwks_cache_age_seconds",
			RelevantIDs: []string{"postmortem-2026-03-auth-outage#2", "postmortem-2026-03-auth-outage#5"},
		},
		{
			Query:       "what HTTP status code did checkout-api return during the outage after the v4.18.0 deploy?",
			RelevantIDs: []string{"postmortem-2026-05-checkout-deploy#1"},
		},
		{
			Query:       "what's the kafka_consumergroup_lag threshold that triggers this runbook?",
			RelevantIDs: []string{"runbook-kafka-consumer-lag#1", "runbook-kafka-consumer-lag#5"},
		},
		{
			Query:       "what's the tx.Rollback() bug in the payments-worker retry loop?",
			RelevantIDs: []string{"runbook-postgres-connection-pool#2", "runbook-postgres-connection-pool#4"},
		},
		{
			Query:       "what was the peak error rate during the auth-gateway outage?",
			RelevantIDs: []string{"postmortem-2026-03-auth-outage#0", "postmortem-2026-03-auth-outage#1"},
		},
		{
			Query:       "how do I check certificate expiry per pod for auth-gateway?",
			RelevantIDs: []string{"runbook-certificate-rotation#2"},
		},

		// --- the trap pair: shared vocabulary, opposite mitigation ---
		{
			Query: "payments-worker keeps queuing PgBouncer connections even during low traffic, and " +
				"pg_stat_activity shows idle-in-transaction rows — should I raise the pool size?",
			RelevantIDs: []string{"runbook-postgres-connection-pool#3", "runbook-postgres-connection-pool#2"},
		},
		{
			Query: "checkout-api p99 latency is climbing during a flash sale and pg_stat_activity shows " +
				"active connections pinned near the pool ceiling — what's the fix?",
			RelevantIDs: []string{"runbook-checkout-latency#3", "runbook-checkout-latency#2"},
		},
	}
}
