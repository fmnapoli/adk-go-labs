# Checkout API — Elevated Latency Runbook

Service: checkout-api. Region: sa-east-1. This runbook covers checkout-api
p99 latency degradation under load, most commonly during traffic surges such
as flash sales or marketing pushes.

## Symptoms

- p99 latency for `checkout-api` exceeds 4000ms, sustained for more than 3
  minutes.
- Prometheus alert `CheckoutAPIHighP99Latency` fires on
  `checkout_api_http_request_duration_seconds{quantile="0.99"} > 4`.
- Dashboards show the error rate climbing toward the 4.2% degraded threshold
  already visible on the fleet status page.
- Customers report the checkout page spinning on "Processing payment..." for
  5-10 seconds before either succeeding or timing out.
- `kubectl top pods -n checkout` shows CPU usage on `checkout-api` pods under
  40%, ruling out CPU starvation as the direct cause.

## Diagnosis

1. Check the Postgres connection pool saturation metric first:
   ```
   curl -s http://checkout-api.internal:9187/metrics | grep checkout_api_db_pool_in_use_ratio
   ```
   A value above 0.92 means the pool is close to exhausted.
2. Confirm with `pg_stat_activity`:
   ```sql
   SELECT count(*) FROM pg_stat_activity
   WHERE datname = 'checkout' AND state = 'active';
   ```
   If this count sits at or near the configured pool ceiling, requests are
   queueing for a connection rather than failing outright — which is why
   latency rises before errors do.
3. Cross-reference with request volume: growth of `checkout_api_requests_total`
   past 3x baseline within a 10-minute window strongly correlates with pool
   exhaustion during flash sales.
4. Rule out the payment gateway as the bottleneck:
   `checkout_api_payment_gateway_call_duration_seconds` should stay under
   800ms; if it has also spiked, the problem is upstream, not the pool.

## Mitigation

- Immediate: scale the connection pool ceiling. The default
  `DB_POOL_MAX_CONNS` is 50; ahead of a known flash sale, raise it to 200 via
  the `checkout-api` Helm values (`db.pool.maxConns=200`).
- If the pool is already saturated and a redeploy is not desirable
  mid-incident, restart pods on a rolling basis to release any connections
  stuck in a half-open state:
  `kubectl rollout restart deployment/checkout-api -n checkout`.
- Add a circuit breaker in front of the payment gateway client so a slow
  gateway does not, by itself, hold connections open long enough to starve
  the pool — this is a standing mitigation, not just an incident-time one.
- If pool saturation recurs outside of announced flash sales, treat it as a
  leak (see `runbook-postgres-connection-pool.md`) rather than a capacity
  problem — the fixes are different.

## Root cause

The most common root cause is a mismatch between the connection pool ceiling
(50 by default) and the concurrency the service receives during a
promotional traffic surge. Each in-flight checkout request holds a
connection for the duration of the order-creation transaction, and when
concurrent requests exceed the pool ceiling, new requests queue rather than
fail — which manifests as latency rather than errors, until the queue itself
times out.

A contributing factor observed in the 2026-01-18 flash sale: the
order-creation transaction included a `SELECT ... FOR UPDATE` against the
`inventory` table that held its row lock for the full duration of the
payment gateway round-trip, extending average connection hold time from
roughly 80ms to over 900ms under load.

## Follow-up

- Pre-scale `db.pool.maxConns` to 200 automatically ahead of any promotion
  tagged in the marketing calendar, rather than relying on an on-call
  engineer to remember.
- Move the `SELECT ... FOR UPDATE` on `inventory` to after the payment
  gateway call returns, so the row lock is held only for the local write,
  not the network round-trip.
- Add a dedicated alert on `checkout_api_db_pool_in_use_ratio > 0.85` as an
  early warning, five minutes before the p99 alert would fire.
- Load-test the 200-connection ceiling against the sa-east-1 Postgres
  primary's `max_connections` setting of 500, to confirm headroom for other
  services sharing the instance.
