# Postmortem: auth-gateway Outage — 2026-03-11

Service: auth-gateway. Region: sa-east-1. Severity: SEV1. Duration: 47
minutes. Peak error rate: 71.5%, matching the error rate still visible on
the fleet status page as of this writing.

## Symptoms

- auth-gateway began returning HTTP 401 for a majority of login and
  token-refresh requests starting at 14:02 UTC.
- Error rate climbed from a baseline of 0.05% to 71.5% within 6 minutes.
- Downstream services (checkout-api, payments-worker) began rejecting
  authenticated requests, surfacing as a secondary spike in checkout-api's
  own error rate.
- Support tickets described users being logged out mid-session and unable
  to log back in.

## Diagnosis

1. `auth_gateway_token_validation_failures_total{reason="signature_invalid"}`
   spiked in lockstep with the error rate — this pointed at JWT signature
   validation, not credential storage (Redis was healthy throughout).
2. Checked the JWKS cache refresh job:
   `auth_gateway_jwks_cache_age_seconds` had climbed past 3600 (its
   configured 1-hour TTL) without refreshing, meaning auth-gateway was
   validating tokens against a signing key that had already rotated
   upstream.
3. Confirmed against the identity provider's key rotation log: the upstream
   OIDC provider rotated its signing key at 13:58 UTC, four minutes before
   symptoms began — consistent with in-flight tokens signed under the new
   key failing validation against the cached old key.
4. `curl -s https://idp.internal/.well-known/jwks.json | jq '.keys[].kid'`
   showed a `kid` that did not match any key in auth-gateway's local cache.

## Mitigation

- Forced an immediate JWKS cache refresh:
  `kubectl exec deploy/auth-gateway -- auth-gatewayctl jwks refresh --force`.
- Once the refresh completed at 14:49 UTC, error rate returned to baseline
  within 90 seconds — confirming the stale cache as the full explanation,
  with no secondary cause.
- No rollback was needed; this was a caching bug, not a bad deploy.

## Root cause

The JWKS cache refresh job used a fixed 1-hour TTL with no jitter and,
critically, no active invalidation on upstream key rotation events — it
relied entirely on the TTL expiring naturally. The identity provider's key
rotation happened to fall 58 minutes into the current cache window, close
enough to the TTL boundary that a race was plausible but not guaranteed;
this time, the cache did not refresh in time and served the stale key set
for the remainder of the window.

## Follow-up

- Subscribe auth-gateway to the identity provider's key-rotation webhook so
  cache invalidation is event-driven instead of TTL-only.
- Reduce the JWKS cache TTL from 3600 seconds to 600 seconds as a
  defense-in-depth measure even after the webhook lands.
- Add an alert on `auth_gateway_jwks_cache_age_seconds > 1800` — half the
  TTL — as an early warning that refresh has stalled.
- Add a synthetic check that validates a freshly minted token against
  auth-gateway every 60 seconds, independent of real user traffic, so a
  stale-cache incident is caught before user-facing error rate climbs.
