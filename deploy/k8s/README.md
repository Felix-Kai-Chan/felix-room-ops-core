# Kubernetes deployment

Base manifests live in `deploy/k8s/base`; staging/production overlays set the
namespace, replica count, image tag and host.

## Bootstrap

```bash
kubectl apply -f deploy/k8s/overlays/staging/namespace.yaml
kubectl -n felix-staging create secret generic felix-secrets \
  --from-literal=DATABASE_URL='postgres://felix:...@postgres:5432/felix?sslmode=require' \
  --from-literal=SESSION_SECRETS='active-secret,old-secret' \
  --from-literal=ADMIN_TOKEN='...'
kubectl apply -k deploy/k8s/overlays/staging
kubectl -n felix-staging wait --for=condition=complete job/felix-migrate --timeout=120s
kubectl -n felix-staging rollout status deploy/felix-server
```

`SESSION_SECRETS` is a comma-separated key ring: the first value signs new
tokens, all values verify existing tokens. Rotate by putting the new key first
and keeping the old key for at least one token TTL.

`/metrics` requires `ADMIN_TOKEN` when the Secret sets it; the pprof port is
only reachable from the `monitoring` namespace by default via NetworkPolicy.

## Rollout / rollback

```bash
kubectl -n felix-production set image deploy/felix-server \
  server=ghcr.io/felix-kai-chan/felix-room-ops-core:v1.2.3
kubectl -n felix-production rollout status deploy/felix-server
kubectl -n felix-production rollout undo deploy/felix-server
```

The migration Job must complete before the Deployment rolls out. On managed
platforms use the equivalent pre-deploy hook or Argo CD sync wave.
