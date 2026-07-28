# Postmortem: checkout-api Full Outage After Deploy — 2026-05-04

Service: checkout-api. Region: sa-east-1. Severity: SEV1. Duration: 22
minutes.

## Symptoms

- Immediately after deploy `checkout-api-v4.18.0` rolled out at 09:14 UTC,
  every checkout request began returning HTTP 500.
- `checkout_api_requests_total{code="500"}` went from near-zero to 100% of
  traffic within 90 seconds of the new pods becoming ready.
- No gradual degradation — this was a hard cutover failure, distinguishable
  from the gradual latency climb described in
  `runbook-checkout-latency.md`.

## Diagnosis

1. `kubectl logs -l app=checkout-api,version=v4.18.0 --tail=50` showed a
   repeated stack trace:
   ```
   panic: runtime error: invalid memory address or nil pointer dereference
   [signal SIGSEGV: segmentation violation code=0x1 addr=0x18 pc=0x9a41f0]
   ...pricing.(*Calculator).ApplyDiscount(...)
   ```
2. Traced the panic to `pricing.Calculator.ApplyDiscount`, which
   dereferenced `promo.Rules` without a nil check. The field is nil
   whenever a cart has no active promotion — the common case, not an edge
   case, which explains the 100% failure rate rather than a partial one.
3. `git log -1 --format=%H -- internal/pricing/calculator.go` on the
   deployed revision confirmed the change landed in the same pull request
   that shipped v4.18.0, three commits before the release tag.
4. Confirmed no config or infrastructure changes accompanied the deploy —
   `kubectl diff` against the previous ConfigMap and Secret showed zero
   drift, isolating the cause to application code.

## Mitigation

- Rolled back to `checkout-api-v4.17.3` at 09:36 UTC via
  `kubectl rollout undo deployment/checkout-api -n checkout`.
- Error rate returned to the healthy baseline within 45 seconds of rollback
  completing.
- No database or cache state required cleanup; the failure was purely
  in-request and left no partial writes.

## Root cause

`pricing.Calculator.ApplyDiscount` assumed `promo.Rules` was always
populated and dereferenced it unconditionally as
`promo.Rules.MaxDiscountPct`. Carts without an active promotion — the
majority of traffic — carry a nil `Rules` field by design, so the new code
path introduced in v4.18.0 crashed on nearly every request. The unit tests
added in the same pull request only covered carts with an active
promotion, so the nil case was never exercised before merge.

## Follow-up

- Added a regression test asserting `ApplyDiscount` returns the unmodified
  price, not a panic, when `promo.Rules` is nil.
- Added a nil check with an explicit early return in `ApplyDiscount` as
  defense in depth, even with the test in place.
- Required a canary stage (5% of traffic for 5 minutes) before full rollout
  for any change touching `internal/pricing/`, since this class of bug is a
  100%-of-traffic failure with no partial-rollout warning otherwise.
- Reviewed six months of merged pull requests touching
  `internal/pricing/` for the same unconditional-dereference pattern; none
  found, but the audit is now a standing checklist item for that directory.
