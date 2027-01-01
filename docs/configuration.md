# Configuration

Kalp reads application configuration from the `.kalp` directory in the Git repository.

## Application resource

An Application selects the repository, registry, and environment used for deployment.

```yaml
apiVersion: kalp.io/v1alpha1
kind: Application
metadata:
  name: payments
  namespace: production
spec:
  repository:
    url: https://github.com/example/payments.git
    branch: main
  registry: ghcr.io/example
  environment: production
```

`metadata.namespace` is the namespace where Kalp creates resources. `spec.environment` selects an entry in the `overrides` map in `kalp.yaml`.

For a private repository, add a Secret reference in the same namespace:

```yaml
spec:
  repository:
    url: https://github.com/example/private-app.git
    branch: main
    secretRef: private-app-git
```

Kalp copies this name to `GitRepository.spec.secretRef`. The Secret must exist in the Application namespace and contain the authentication fields that Flux expects.

## `.kalp` directory

```text
.kalp/
├── kalp.yaml
├── secrets.enc.yaml
└── manifests/
```

`kalp.yaml` is required. `secrets.enc.yaml` and `manifests/` are optional. Kalp rejects unexpected non-manifest files inside `.kalp/`.

Changes to `kalp.yaml` or `secrets.enc.yaml` change the configuration hash. Changes under `manifests/` are reconciled by Flux from the same `GitRepository`. Changes outside `.kalp/` change the source hash. The build hash combines the source hash, the Application registry, and resolved build settings such as `image.dockerfile`, `image.target`, image repository, and build mode.

## `kalp.yaml`

`kalp.yaml` accepts four top-level fields:

- `workload`: workload definitions. At least one workload is required.
- `volume`: volume names and sizes.
- `config`: named groups of key-value pairs that become ConfigMaps.
- `overrides`: environment-specific changes to `workload`, `volume`, and `config`.

Kalp rejects unknown fields in `kalp.yaml`.

### Workload fields

The `workload` field is a map from workload name to workload definition.

| Field | Required | Meaning |
| --- | --- | --- |
| `type` | No | `deployment`, `stateful`, or `job`. The default is `deployment`. |
| `image` | Yes | Container image. Use `kalp://build` to use the image built from the repository. |
| `replicas` | No | Replica count. The default is `1`. For a Job, this sets `parallelism` and `completions`. |
| `cpu` | No | Kubernetes CPU quantity. Kalp sets it as both the request and the limit. |
| `memory` | No | Kubernetes memory quantity. Kalp sets it as both the request and the limit. |
| `ports` | No | TCP ports. Kalp creates a Service when this list is not empty. |
| `env` | No | Literal environment variables. Kalp also injects `POD_NAME`, `POD_NAMESPACE`, `POD_IP`, and `NODE_NAME` from the Downward API. An explicit `env` entry with the same name overrides the built-in value. |
| `config` | No | ConfigMap names to import with `envFrom`. Each name must exist in `config`. |
| `secrets` | No | Secret group names to import with `envFrom`. Each group must exist in `secrets.enc.yaml`. |
| `command` | No | Container command. |
| `args` | No | Container arguments. |
| `mounts` | No | Map from volume name to container mount path. Each volume must exist in `volume`. |
| `routes` | No | Ingress routes with `host`, `port`, optional `paths`, and `tls`. Each port must exist in `ports`. |

A workload becomes a Deployment, StatefulSet, or Job. When a workload has ports, Kalp also creates a Service with the same name. When a workload has routes, Kalp creates an Ingress with prefix path matching. Routes with the same host merge into one Ingress rule with multiple paths.

When a workload has mounts, Deployments use the `Recreate` strategy. StatefulSets declare the mounted volumes as `volumeClaimTemplates`.

### Volumes

`volume` maps a volume name to a storage size.

```yaml
volume:
  data: 10Gi
```

Kalp creates persistent volume claims with the `longhorn` storage class and `ReadWriteOnce` access mode. With `APP_ENV=dev`, Kalp uses the `local-path` storage class instead. A StatefulSet uses a `volumeClaimTemplate` and does not get a separate claim unless another workload also uses that volume.

### Configuration groups

`config` maps a group name to key-value pairs.

```yaml
config:
  app:
    LOG_LEVEL: info
    APP_MODE: production
```

Kalp creates a ConfigMap named `<application>-<group>`. A workload imports it when its `config` list contains the group name.

### Environment overrides

`overrides` maps an environment name to a partial set of `workload`, `volume`, and `config` values.

```yaml
workload:
  api:
    image: kalp://build
    replicas: 2

overrides:
  staging:
    workload:
      api:
        replicas: 1
```

Kalp resolves the override selected by `spec.environment`. Provided workload fields replace base fields. Workload `env` and `mounts` maps merge with the base values. The top-level `volume` map merges with the base values, and the top-level `config` map merges by group and key.

### Routes

```yaml
workload:
  api:
    image: ghcr.io/example/api:latest
    ports:
      - 8080
    routes:
      - host: api.example.com
        port: 8080
        paths:
          - /
        tls: true
```

The route port must appear in the workload `ports` list. The host must not be empty. `paths` defaults to `["/"]` and each path must start with `/`. Multiple routes with the same host merge into one Ingress rule.

With `tls: true`, the controller derives a TLS Secret name from the host, adds the Ingress TLS settings, and adds the cert-manager cluster issuer annotation. The issuer comes from `KALP_CERT_MANAGER_ISSUER` and defaults to `letsencrypt`. `KALP_INGRESS_CLASS` sets `ingressClassName` when it is not empty.

For advanced ingress-controller settings, omit `routes` for that workload and define the Ingress and supporting resources in `.kalp/manifests/`. The generated Service is named `<application>-<workload>`.

## `secrets.enc.yaml`

`secrets.enc.yaml` is a SOPS-encrypted YAML file. Its plaintext form is a map from secret group name to key-value pairs.

```yaml
database:
  username: app
  password: change-me
```

Kalp creates one Kubernetes Secret per group. The Secret name is `<application>-<group>`. A workload imports the group when its `secrets` list contains the group name.

See [Secrets](secrets.md) for key creation, encryption, and decryption.

## `manifests/`

Files under `manifests/` contain raw Kubernetes YAML. A file can contain multiple documents. Every document must be an object.

Kalp validates the files and manages an owned Flux `Kustomization` for them. Flux applies, prunes, and corrects drift for the manifests. The Flux `kustomize-controller` must be installed in the cluster.

Kalp validates these rules:

- Every document must be an object.
- Every object must be namespaced. Kalp rejects cluster-scoped objects.
- If a manifest sets `metadata.namespace`, it must match the Application namespace.
- If `metadata.namespace` is empty, Flux uses the Application namespace through `targetNamespace`.

Kalp creates one Flux `Kustomization` named `kalp-<application>` with:

- source reference to the Application's `GitRepository`
- path `./.kalp/manifests`
- target namespace set to the Application namespace
- `prune: true`
- one-minute interval

Flux prunes manifests that were removed from Git and corrects drift during reconciliation. Raw manifests do not receive Kalp labels or `kalp.io/applied-hash`.

## Resource names

- ConfigMap: `<application>-<group>`
- Kubernetes Secret: `<application>-<group>`
- Standalone PersistentVolumeClaim: `<application>-<volume>`
- Deployment, StatefulSet, Service, and Ingress: `<application>-<workload>`
- Workload Job: `kalp-job-<hash>`
- Build resource: `<application>-build`
- Build Job: `kalp-build-<hash>`
- Built image: `<registry>/<application>:<build hash>`
- Built image with a target: `<registry>/<application>-<target>:<build hash>`
- Flux Kustomization: `kalp-<application>`

The Application owns the Build resource, and the Build owns its build Jobs. The Build controller writes build progress and results in Build status.

Kalp removes generated configuration resources when their `kalp.io/config-hash` label differs from the current configuration hash. It also removes built-image workload Jobs whose `kalp.io/build-id` label differs from the current build ID.

## Validation

Kalp validates the bundle before it applies resources:

- At least one workload must exist.
- Every workload must have an image and a supported type.
- Replicas must not be negative.
- Route hosts must not be empty, and route ports must exist in `ports`.
- Every referenced volume, configuration group, and secret group must exist.
- Volume names and sizes must not be empty.
- A build unit with a non-default Dockerfile or a target must reference a Dockerfile that exists in the artifact.
- Raw manifest documents must be objects.
- Raw manifests must be namespaced resources. Cluster-scoped resources are rejected.
- A raw manifest that sets `metadata.namespace` must use the Application namespace.

## Complete example

```yaml
workload:
  api:
    type: deployment
    image: kalp://build
    replicas: 2
    cpu: 250m
    memory: 256Mi
    ports:
      - 8080
    env:
      LOG_LEVEL: info
    config:
      - app
    secrets:
      - database
    mounts:
      data: /var/lib/data
    routes:
      - host: api.example.com
        port: 8080

volume:
  data: 10Gi

config:
  app:
    APP_MODE: production

overrides:
  staging:
    workload:
      api:
        replicas: 1
```

The example references the `database` secret group, so `.kalp/secrets.enc.yaml` must define that group.
