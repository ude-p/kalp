# Logging

Kalp uses Fluent Bit to collect container logs and Loki to store them. The Kalp API queries Loki for the logs endpoint.

## Manifests

The logging stack lives under `config/logging/`:

- `namespace.yaml` creates the `logging` namespace.
- `loki.yaml` creates the Loki ConfigMap, Service, and StatefulSet.
- `fluent-bit.yaml` creates the Fluent Bit ServiceAccount, RBAC, ConfigMap, and DaemonSet.

Apply the namespace first, then Loki, then Fluent Bit:

```sh
kubectl apply -f config/logging/namespace.yaml
kubectl apply -f config/logging/loki.yaml
kubectl apply -f config/logging/fluent-bit.yaml
```

Loki uses a 10Gi PersistentVolumeClaim with the `longhorn` storage class.

## Fluent Bit collection

Fluent Bit runs as a DaemonSet on every node. It runs with a toleration for all node taints.

The DaemonSet mounts these paths:

- `/var/log` from the node, read-only.
- `/var/lib/docker/containers` from the node, read-only.
- `/var/lib/fluent-bit` from the node for its state database.

The `tail` input reads `/var/log/containers/*.log`. It uses the CRI multiline parser and limits the memory buffer to 5MB.

The Kubernetes filter adds pod and namespace metadata. It merges JSON log lines into `log_processed`, enables the Kubernetes logging parser and exclusions, and disables annotations.

## Loki labels

Fluent Bit sends these Loki labels:

| Label | Source |
| --- | --- |
| `job` | Always `fluent-bit`. |
| `namespace` | The Pod namespace. |
| `application` | The Pod label `kalp.io/application`. |
| `component` | The Pod label `kalp.io/component`. |
| `workload` | The Pod label `kalp.io/workload`. |

Fluent Bit sends these values as structured metadata:

| Field | Source |
| --- | --- |
| `pod` | The Pod name. |
| `container` | The container name. |
| `build_id` | The Pod label `kalp.io/build-id`. |

Workload Pods have `kalp.io/component=workload`, `kalp.io/application`, and `kalp.io/workload` labels. Build Pods have `kalp.io/component=build`, `kalp.io/application`, and `kalp.io/build-id` labels.

`build_id` is structured metadata, not a Loki label. The logs API filters it with LogQL:

```text
{namespace="production", application="payments", component="build"} | build_id="<id>"
```

Workload log queries use the `workload` label:

```text
{namespace="production", application="payments", component="workload", workload="api"}
```

## Loki storage

Loki runs as a single-replica StatefulSet with these settings:

- HTTP port `3100` and gRPC port `9096`.
- Filesystem storage under `/loki`.
- TSDB schema `v13`.
- In-memory ring with replication factor `1`.
- Authentication disabled.
- Structured metadata enabled.
- Retention period of `168h` (7 days).
- Compaction interval of `10m`.

The Service is available at:

```text
loki.logging.svc.cluster.local:3100
```

The Kalp Loki client uses the fixed URL `http://loki.logging.svc.cluster.local:3100`. The client has a 10 second HTTP timeout.

## Querying logs

The Kalp API exposes logs through:

```http
GET /v1/namespaces/{namespace}/applications/{name}/logs
Authorization: Bearer <token>
```

The API first checks that the Application exists. It then sends a `query_range` request to Loki.

Query parameters:

- `component`: `workload` (default) or `build`.
- `workload`: optional workload name for workload logs.
- `build`: build ID, build hash, or `latest` for build logs.
- `since`: positive duration or RFC3339 timestamp. The default is `1h`.
- `tail`: number of entries. The default is `200`, and the maximum is `1000`.

The API returns newline-delimited JSON. See [API](api.md) for the full request and response format.
