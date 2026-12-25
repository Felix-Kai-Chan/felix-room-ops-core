# Observability deployment

Manifests/values in this directory are standard Helm values for upstream
charts; no custom CRDs beyond the charts themselves.

## 1. Prometheus + Grafana + Alertmanager

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  -n monitoring --create-namespace \
  -f deploy/observability/values-kube-prometheus-stack.yaml
```

Prometheus scrapes `felix-server.felix-production.svc.cluster.local:10000/metrics`
with `felix-prometheus-token/admin-token`. Create that Secret from the same
value as `ADMIN_TOKEN`:

```bash
kubectl -n monitoring create secret generic felix-prometheus-token \
  --from-literal=admin-token="$ADMIN_TOKEN"
```

Apply alert and recording rules:

```bash
kubectl apply -f deploy/observability/prometheusrule.yaml
# Plain Prometheus (not Operator) users can load prometheus-rules.yaml via rule_files.
```

Grafana dashboard ConfigMap:

```bash
kubectl apply -f deploy/observability/grafana-dashboard.yaml
```

## 2. Loki + Promtail

```bash
helm repo add grafana https://grafana.github.io/helm-charts
helm upgrade --install loki grafana/loki -n monitoring \
  -f deploy/observability/values-loki.yaml
helm upgrade --install promtail grafana/promtail -n monitoring \
  -f deploy/observability/values-promtail.yaml
```

Grafana data source `Loki` is configured in the kube-prometheus-stack values.
Logs include `request_id`, so a failing HTTP request can be correlated with
structured JSON logs and the agent audit trail.

## 3. OTel tracing

Set `OTEL_EXPORTER_OTLP_ENDPOINT` (OTLP/HTTP, e.g. `http://otel-collector.monitoring:4318`)
to emit spans for HTTP requests, Agent runs, tool calls and approvals. `request_id`
is attached to spans/logs, and trace headers are propagated when a request is
proxied to the room owner. Empty endpoint keeps the noop tracer.

To view traces add a collector + Tempo/Jaeger; the app only needs the OTLP
endpoint and optional `OTEL_EXPORTER_OTLP_HEADERS` (`k=v,k2=v2`).

## 4. Notes

- `/metrics` requires `ADMIN_TOKEN` in production; keep that Secret out of git.
- The pprof port (6060) is only allowed from the `monitoring` namespace by the
  NetworkPolicy in `deploy/k8s/base/networkpolicy.yaml`.
