# Search Indexer — Kafka Consumer Lag Runbook

Service: search-indexer. Region: us-east-1. search-indexer consumes the
`catalog-updates` Kafka topic and writes to the `products-v3` Elasticsearch
index; this runbook covers consumer lag that delays search freshness
without necessarily showing up as an HTTP error rate.

## Symptoms

- `kafka_consumergroup_lag{group="search-indexer", topic="catalog-updates"}`
  exceeds 50000 messages.
- Search results for newly published or updated products are stale for more
  than 10 minutes.
- search-indexer's own error rate stays near its healthy baseline of 0.3% —
  lag is a freshness problem, not an availability one, so standard
  error-rate alerting misses it.
- `kubectl logs -l app=search-indexer --tail=200` shows no exceptions, just
  a steadily growing gap between `committed offset` and `log end offset` in
  the periodic consumer heartbeat lines.

## Diagnosis

1. Confirm lag and identify which partitions are behind:
   ```
   kafka-consumer-groups.sh --bootstrap-server kafka.internal:9092 \
     --describe --group search-indexer
   ```
2. Check whether lag is uniform across all 12 partitions of
   `catalog-updates` or concentrated on one — uniform lag points to indexer
   throughput, concentrated lag points to a hot partition (usually one
   merchant publishing a bulk catalog update).
3. Check indexer throughput: `search_indexer_documents_indexed_total`
   should advance at least 800 documents/s under normal load. A rate below
   300/s while lag climbs indicates the indexer itself is the bottleneck,
   not Kafka.
4. Check Elasticsearch bulk indexing latency:
   `elasticsearch_bulk_request_duration_seconds{index="products-v3"}` above
   2s per bulk request explains a throughput drop even with healthy
   consumer fetch rates.

## Mitigation

- If lag is uniform and Elasticsearch bulk latency is normal, scale out
  consumers: search-indexer's consumer group can run up to 12 replicas, one
  per partition. Check the current count with
  `kubectl get deployment search-indexer -o jsonpath='{.spec.replicas}'`
  and scale toward 12.
- If Elasticsearch bulk latency is the bottleneck, reduce the bulk batch
  size from the default of 2000 documents to 500 — larger batches were
  causing bulk request timeouts that the indexer silently retried,
  amplifying the real lag.
- If lag is concentrated on a single hot partition, no amount of horizontal
  scaling helps within that partition; throttle the source topic's producer
  for that merchant instead.
- As a stop-gap, widen the freshness SLA communicated to stakeholders from
  10 minutes to 30 minutes while the batch-size fix rolls out; do not
  silently accept degraded freshness without communicating it.

## Root cause

The 2026-04 recurrence traced back to `products-v3`'s bulk indexing batch
size being raised from 500 to 2000 documents per request as a
well-intentioned throughput optimization. Above roughly 1200 documents per
bulk request, Elasticsearch's bulk thread pool queue on the `products-v3`
cluster started rejecting requests with `es_rejected_execution_exception`,
which the indexer retried with exponential backoff — masking the real
cause as "slow Elasticsearch" rather than "batch too large."

## Follow-up

- Cap the bulk batch size at 500 documents in search-indexer's config, and
  reference this runbook in a comment so nobody re-optimizes it back up.
- Add a dashboard panel for `es_rejected_execution_exception` count scoped
  to the `products-v3` index specifically, not just aggregate cluster
  health.
- Alert directly on `kafka_consumergroup_lag > 50000` sustained for 5
  minutes, independent of the freshness-based alert, so partition-level
  problems surface before the SLA breach.
- Document the partition-to-replica mapping (12 partitions, up to 12
  replicas) in the search-indexer README so scaling decisions do not
  require re-deriving it during an incident.
