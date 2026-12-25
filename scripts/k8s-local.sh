#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

CLUSTER="${CLUSTER:-felix}"
NAMESPACE="${NAMESPACE:-felix-staging}"
IMAGE="${IMAGE:-ghcr.io/felix-kai-chan/felix-room-ops-core}"
WEB_IMAGE="${WEB_IMAGE:-ghcr.io/felix-kai-chan/felix-room-ops-core-web}"
TAG="${TAG:-local-$(date +%s)}"

for c in docker kubectl kind go npm; do
  command -v "$c" >/dev/null 2>&1 || { echo "k8s-local: missing $c" >&2; exit 2; }
done

if ! kind get clusters | grep -qx "$CLUSTER"; then
  echo "k8s-local: creating kind cluster $CLUSTER"
  kind create cluster --name "$CLUSTER" --wait 180s
fi
kubectl config use-context "kind-$CLUSTER" >/dev/null

echo "k8s-local: building binaries and frontend"
rm -rf /tmp/felix-local-image
mkdir -p /tmp/felix-local-image/bin /tmp/felix-local-image/web
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/felix-local-image/bin/server ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/felix-local-image/bin/migrate ./cmd/migrate
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/felix-local-image/bin/webfront ./cmd/webfront
(cd web && npm run build >/dev/null)
cp -R web/dist /tmp/felix-local-image/web/dist
cat > /tmp/felix-local-image/Dockerfile.backend <<'DOCKER'
FROM alpine:3.19
RUN addgroup -g 10001 -S app && adduser -S -u 10001 -G app app
COPY bin/server /usr/local/bin/server
COPY bin/migrate /usr/local/bin/migrate
USER 10001:10001
EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/server"]
DOCKER
cat > /tmp/felix-local-image/Dockerfile.web <<'DOCKER'
FROM alpine:3.19
RUN addgroup -g 10001 -S app && adduser -S -u 10001 -G app app
COPY bin/webfront /usr/local/bin/webfront
COPY web/dist /app/dist
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/webfront"]
DOCKER
docker build -f /tmp/felix-local-image/Dockerfile.backend -t "$IMAGE:$TAG" /tmp/felix-local-image >/dev/null
docker build -f /tmp/felix-local-image/Dockerfile.web -t "$WEB_IMAGE:$TAG" /tmp/felix-local-image >/dev/null

load_image() {
  local image="$1" name="$2"
  if kind load docker-image --name "$CLUSTER" "$image" >/dev/null 2>&1; then
    return
  fi
  # Docker Desktop + containerd image store can produce a multi-platform
  # archive that `kind load` cannot import; fall back to a single tar import.
  local tar="/tmp/${name}.tar"
  docker save "$image" -o "$tar"
  docker exec -i "${CLUSTER}-control-plane" sh -c "cat > /tmp/${name}.tar" < "$tar"
  docker exec "${CLUSTER}-control-plane" ctr --namespace=k8s.io images import --digests=false "/tmp/${name}.tar" >/dev/null
}
# Postgres is only needed by this local overlay.
docker pull --platform linux/amd64 postgres:18-alpine >/dev/null
load_image postgres:18-alpine postgres
load_image "$IMAGE:$TAG" app
load_image "$WEB_IMAGE:$TAG" web

echo "k8s-local: applying postgres + secret + app"
kubectl apply -f deploy/k8s/local/postgres.yaml
kubectl -n "$NAMESPACE" rollout status deploy/postgres --timeout=120s
kubectl -n "$NAMESPACE" create secret generic felix-secrets \
  --from-literal=DATABASE_URL='postgres://felix:felix@postgres:5432/felix?sslmode=disable' \
  --from-literal=SESSION_SECRETS='local-dev-secret-change-me' \
  --from-literal=ADMIN_TOKEN='local-admin-token' \
  --from-literal=AGENT_LLM_API_KEY='' \
  --from-literal=OIDC_CLIENT_SECRET='' \
  --dry-run=client -o yaml | kubectl apply -f -
scripts/k8s.sh deploy staging
# The overlay uses the staging tag for the migration Job; switch workloads to
# the immutable local tag so kubelet does not reuse a stale cached image.
kubectl -n "$NAMESPACE" set image deploy/felix-server "server=$IMAGE:$TAG" >/dev/null
kubectl -n "$NAMESPACE" set image deploy/felix-web "web=$WEB_IMAGE:$TAG" >/dev/null
kubectl -n "$NAMESPACE" rollout status deploy/felix-server --timeout=120s
kubectl -n "$NAMESPACE" rollout status deploy/felix-web --timeout=120s

echo "k8s-local: ready; run scripts/k8s.sh login staging"
