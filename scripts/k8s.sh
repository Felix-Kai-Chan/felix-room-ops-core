#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

CMD="${1:-login}"
ENV_NAME="${2:-staging}"

have_kubectl() {
  command -v kubectl >/dev/null 2>&1 || { echo "k8s: kubectl is required" >&2; exit 2; }
}

case "$CMD" in
  deploy)
    have_kubectl
    NAMESPACE="${NAMESPACE:-felix-$ENV_NAME}"
    if ! kubectl get namespace "$NAMESPACE" >/dev/null 2>&1; then
      echo "k8s: namespace $NAMESPACE does not exist; apply namespace first" >&2
      exit 1
    fi
    if ! kubectl -n "$NAMESPACE" get secret felix-secrets >/dev/null 2>&1; then
      echo "k8s: missing secret $NAMESPACE/felix-secrets (see deploy/k8s/README.md)" >&2
      exit 1
    fi
    echo "k8s: validate $ENV_NAME"
    scripts/k8s-validate.sh
    echo "k8s: apply migrations job and workloads ($ENV_NAME)"
    kubectl -n "$NAMESPACE" delete job felix-migrate --ignore-not-found >/dev/null 2>&1 || true
    kubectl apply -k "deploy/k8s/overlays/$ENV_NAME"
    kubectl -n "$NAMESPACE" wait --for=condition=complete job/felix-migrate --timeout=120s
    kubectl -n "$NAMESPACE" rollout status deploy/felix-server --timeout=120s
    kubectl -n "$NAMESPACE" rollout status deploy/felix-web --timeout=120s
    ;;
  login)
    have_kubectl
    NAMESPACE="${NAMESPACE:-felix-$ENV_NAME}"
    WEB_PORT="${WEB_PORT:-18080}"
    OPEN="${OPEN:-1}"
    echo "k8s: port-forward $NAMESPACE/felix-web :$WEB_PORT"
    kubectl -n "$NAMESPACE" port-forward svc/felix-web "$WEB_PORT:80" >/tmp/felix-k8s-web.log 2>&1 &
    PF_PID=$!
    trap 'kill "$PF_PID" >/dev/null 2>&1 || true' EXIT INT TERM
    for _ in $(seq 1 60); do
      if curl -fsS "http://127.0.0.1:$WEB_PORT/" >/dev/null 2>&1; then break; fi
      sleep 0.25
    done
    if ! curl -fsS "http://127.0.0.1:$WEB_PORT/healthz" >/dev/null 2>&1; then
      echo "k8s: frontend/backend not ready; see /tmp/felix-k8s-web.log" >&2
      exit 1
    fi
    URL="http://127.0.0.1:$WEB_PORT/?demo=1&seats=${SEATS:-6}"
    echo "k8s: login URL $URL"
    if [ "$OPEN" = "1" ]; then
      if command -v open >/dev/null 2>&1; then open "$URL" || true
      elif command -v xdg-open >/dev/null 2>&1; then xdg-open "$URL" >/dev/null 2>&1 || true
      fi
    fi
    echo "k8s: Ctrl-C to stop port-forward"
    wait "$PF_PID"
    ;;
  status)
    have_kubectl
    NAMESPACE="${NAMESPACE:-felix-$ENV_NAME}"
    kubectl -n "$NAMESPACE" get deploy,pod,svc,ingress,hpa,pdb,job
    ;;
  *)
    echo "usage: $0 [deploy <staging|production>|login <staging|production>|status <staging|production>]" >&2
    exit 2
    ;;
esac
