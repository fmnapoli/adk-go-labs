# Postgres Connection Pool Exhaustion — General Runbook

Applies to any Postgres-backed service sitting behind PgBouncer; most
recently triggered by payments-worker. Region: sa-east-1.

## Symptoms

- PgBouncer client connections queued: `pgbouncer_pools_cl_waiting` stays
  above 0 for more than 60 seconds.
- payments-worker job processing latency increases even though
  payments-worker's own error rate stays at its healthy baseline of 0.01% —
  the queue backs up before anything actually errors.
- ```sql
  SELECT count(*) FROM pg_stat_activity
  WHERE application_name = 'payments-worker';
  ```
  returns a count pinned at the pool ceiling of 30 for extended periods, not
  fluctuating with load the way a traffic-driven saturation would.
- Unlike traffic-driven pool exhaustion, this pattern shows up during
  low-traffic windows too — the giveaway that it is a leak, not capacity.

## Diagnosis

1. Check idle-in-transaction connections, the signature of a leak rather
   than legitimate load:
   ```sql
   SELECT pid, state, now() - state_change AS idle_for, query
   FROM pg_stat_activity
   WHERE application_name = 'payments-worker' AND state = 'idle in transaction'
   ORDER BY idle_for DESC;
   ```
2. Any row with `idle_for` over 5 minutes is a leaked connection —
   payments-worker never holds a transaction open longer than 2 seconds by
   design.
3. Inspect the retry loop: the `processPayment` worker wraps each attempt in
   `db.BeginTx`, but the retry path (triggered on gateway timeout) only
   calls `tx.Rollback()` on the third and final attempt, not on attempts one
   and two. Two out of three retried payments leak a transaction.
4. Confirm the pattern in logs:
   `grep 'payment gateway timeout, retrying' payments-worker.log | wc -l`
   correlated against the leaked-connection count from step 2 — they should
   track 1:1.

## Mitigation

- Immediate: restart the affected `payments-worker` pods to release leaked
  connections: `kubectl rollout restart deployment/payments-worker -n
  payments`.
- Set PgBouncer's `server_idle_timeout` to 120 seconds so idle-in-transaction
  connections get reclaimed automatically even before the leak itself is
  fixed.
- Do not raise the pool ceiling as a workaround — that only delays the
  exhaustion, since every retried payment still leaks a connection. This is
  the opposite of the correct fix for a checkout-api-style traffic surge,
  where raising the ceiling is the right move.
- Page the payments-worker on-call directly rather than routing through the
  general database on-call; this is an application bug, not a capacity
  issue.

## Root cause

A code defect in `processPayment`'s retry path: `tx.Rollback()` was only
called in the final `else` branch of the retry loop instead of in a
`defer`, so the first two of three retry attempts on a gateway timeout left
their transaction open indefinitely. Each leaked transaction holds one
PgBouncer server connection until the pod restarts or `server_idle_timeout`
reclaims it.

## Follow-up

- Refactor `processPayment` to `defer tx.Rollback()` unconditionally,
  matching the pattern already used in checkout-api's order-creation path.
- Add a Grafana panel plotting `pg_stat_activity` rows with
  `state = 'idle in transaction'` per application, alerting above zero
  sustained for 10 minutes.
- Add a unit test asserting that every retry branch, not just the final one,
  releases its transaction.
- Audit other workers using the same retry-with-transaction pattern for the
  identical bug.
