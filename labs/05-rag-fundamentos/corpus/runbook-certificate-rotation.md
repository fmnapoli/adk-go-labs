# auth-gateway — TLS Certificate Rotation Runbook

Service: auth-gateway. Region: sa-east-1. Covers routine and emergency
rotation of the mTLS certificate auth-gateway presents to downstream
services, and the failure mode where rotation completes on the certificate
authority side but does not propagate to every pod.

## Symptoms

- A subset of auth-gateway pods (not all) begin failing mTLS handshakes
  with downstream services shortly after a scheduled certificate rotation.
- `auth_gateway_mtls_handshake_failures_total` increases only on some pod
  labels, not cluster-wide — the tell that this is a propagation problem,
  not a bad certificate.
- Token refresh latency increases on affected pods specifically, since
  failed handshakes trigger a retry with backoff before falling back to a
  healthy pod via the service mesh.
- `openssl s_client -connect <pod-ip>:8443 -showcerts 2>/dev/null | openssl
  x509 -noout -enddate` on an affected pod shows an expiry date earlier
  than the certificate served by unaffected pods.

## Diagnosis

1. List the certificate expiry per pod to find the split:
   ```
   for pod in $(kubectl get pods -l app=auth-gateway -o name); do
     echo "$pod: $(kubectl exec $pod -- openssl x509 -in /etc/certs/tls.crt -noout -enddate)"
   done
   ```
2. Compare against the certificate authority's issuance log to find the
   rotation timestamp: `cert-manager` events for the `auth-gateway-mtls`
   Certificate resource.
3. Pods created or restarted after the rotation timestamp mount the new
   certificate via the projected volume; pods running since before rotation
   keep the old certificate in their volume cache until restarted, because
   the kubelet's projected-volume refresh interval (default 60 seconds)
   applies to the Secret content, but the auth-gateway process itself only
   re-reads the certificate file at startup, not on file change.
4. Confirm by checking pod age:
   `kubectl get pods -l app=auth-gateway -o jsonpath='{range
   .items[*]}{.metadata.name}{"\t"}{.status.startTime}{"\n"}{end}'` — pods
   older than the rotation timestamp are the affected set.

## Mitigation

- Restart every auth-gateway pod so each replica re-reads the freshly
  rotated certificate from its mounted volume:
  `kubectl rollout restart deployment/auth-gateway -n auth`.
- Do not wait for natural pod churn — the default rotation window is 30
  days before expiry, and letting pods age out naturally means some run on
  a soon-to-expire certificate for weeks.
- Verify after the restart that all pods report the same `enddate` before
  closing the incident.

## Root cause

`cert-manager` rotates the underlying Kubernetes Secret in place, and the
kubelet updates the mounted volume within its refresh interval, but
auth-gateway's process only loads `/etc/certs/tls.crt` into memory once at
startup — there is no file-watch or SIGHUP handler to pick up the change.
Pods that have been running since before the rotation silently keep serving
the old certificate from memory until they restart for an unrelated
reason, at which point they pick up whatever is currently mounted.

## Follow-up

- Add a file-watch on `/etc/certs/tls.crt` in auth-gateway using
  `fsnotify`, with a graceful in-process certificate swap on change,
  removing the dependency on pod restarts entirely.
- Until the file-watch ships, add a scheduled
  `kubectl rollout restart deployment/auth-gateway` triggered automatically
  5 minutes after every `cert-manager` renewal event for
  `auth-gateway-mtls`.
- Add the per-pod expiry check from the diagnosis section as a scheduled
  synthetic check, alerting if any two pods report different `enddate`
  values for more than 10 minutes.
- Document the 30-day rotation window and the propagation caveat in the
  auth-gateway on-call handbook, since this has now caused two separate
  incidents with the same root cause.
