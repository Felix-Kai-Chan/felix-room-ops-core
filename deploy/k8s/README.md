# Kubernetes deployment

Base manifests live in `deploy/k8s/base`; staging/production overlays set the
namespace, replica count, image tag and host.

## 官方 API 模板映射

所有资源都是 Kubernetes 官方 API 的标准对象，没有自定义 CRD：

| 文件 | API/对象 | 官方模板 | 可改参数 |
|---|---|---|---|
| `frontend-deployment.yaml` / `frontend-service.yaml` | `apps/v1 Deployment` / `v1 Service` | Deployment/Service | web image、replicas、Nginx 端口 |
| `deployment.yaml` | `apps/v1 Deployment` | Deployment | image、replicas、resources、探针、`INSTANCE_ENDPOINT` |
| `service.yaml` | `v1 Service` | Service | port、selector |
| `ingress.yaml` | `networking.k8s.io/v1 Ingress` | Ingress | host、TLS secret、WebSocket 超时注解 |
| `hpa.yaml` | `autoscaling/v2 HPA` | HorizontalPodAutoscaler | min/max、CPU 阈值、扩缩容策略 |
| `pdb.yaml` | `policy/v1 PDB` | PodDisruptionBudget | minAvailable |
| `migrate-job.yaml` | `batch/v1 Job` | Job | image、backoffLimit、TTL |
| `networkpolicy.yaml` | `networking.k8s.io/v1 NetworkPolicy` | NetworkPolicy | 允许的命名空间/端口 |
| `configmap.yaml` / `secret.example.yaml` | `v1 ConfigMap/Secret` | ConfigMap/Secret | 所有运行参数、密钥 |

`INSTANCE_ID`/`INSTANCE_ENDPOINT` 使用官方 Downward API（`metadata.name` / `status.podIP`），
多副本租约才能把请求转发到正确 owner。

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
kubectl -n felix-production set image deploy/felix-web \
  web=ghcr.io/felix-kai-chan/felix-room-ops-core-web:v1.2.3
kubectl -n felix-production rollout status deploy/felix-server
kubectl -n felix-production rollout undo deploy/felix-server
```

The migration Job must complete before the Deployment rolls out. On managed
platforms use the equivalent pre-deploy hook or Argo CD sync wave.
