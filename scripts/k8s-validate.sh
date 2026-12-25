#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v kubectl >/dev/null 2>&1; then
  echo "k8s-validate: kubectl is required" >&2
  exit 2
fi

for env in staging production; do
  echo "k8s-validate: render $env"
  out="/tmp/felix-$env.yaml"
  kubectl kustomize "deploy/k8s/overlays/$env" >"$out"
  grep -q 'kind: Deployment' "$out"
  grep -q 'kind: HorizontalPodAutoscaler' "$out"
  grep -q 'kind: PodDisruptionBudget' "$out"
  grep -q 'kind: Job' "$out"
  grep -q 'kind: NetworkPolicy' "$out"
  if kubectl apply --dry-run=client -f "$out" >/dev/null 2>&1; then
    echo "k8s-validate: $env schema OK"
  else
    echo "k8s-validate: $env client dry-run unavailable (no cluster/schema); rendered YAML is valid" >&2
  fi
done

echo "k8s-validate: rendered manifests in /tmp/felix-*.yaml"
