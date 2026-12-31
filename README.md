# Kalp

Kalp is a Kubernetes controller for deploying applications from Git repositories. It uses Flux to fetch source artifacts and apply raw manifests, reads the `.kalp` configuration, applies generated Kubernetes resources, builds container images, and manages application namespaces and age key pairs.

## Features

- Watches Kalp Application resources and reconciles their Git source, configuration, builds, and Kubernetes workloads.
- Builds with BuildKit when the repository contains a `Dockerfile`, or with Cloud Native Buildpacks otherwise.
- Uses registry-backed build caches.
- Applies ConfigMaps, Secrets, PVCs, Deployments, StatefulSets, Jobs, Services, and Ingresses from `.kalp/kalp.yaml`.
- Delegates raw Kubernetes manifests in `.kalp/manifests/` to a Flux `Kustomization`.
- Supports SOPS-encrypted secrets in `.kalp/secrets.enc.yaml` and decrypts them with the Application private key.
- Creates application namespaces and age key pairs through `ApplicationKey`.
- Uses leader election so only one controller replica reconciles resources.

## Architecture

Kalp runs the Application controller, the Build controller, and the ApplicationKey controller in the same manager process. The Application controller coordinates source resolution, configuration, workloads, and manifests. The Build controller owns build Jobs and reports build results through `Build` status. The ApplicationKey controller creates application namespaces and age key pairs.

```text
Flux source-controller
        |
        | GitRepository artifact
        v
ApplicationReconciler
        |
        +--> Config pipeline
        |      .kalp/kalp.yaml and secrets -> generated resources
        |
        +--> Manifest reconciliation
        |      .kalp/manifests -> Flux Kustomization
        |
        +--> Build resource
               |
               v
        BuildReconciler
               |
               +--> build Jobs -> registry image
               `--> Build status (Building, Ready, Failed)
        |
        +--> Workload apply and prune
               generated resources and built image tags

ApplicationKeyReconciler
        |-- namespace
        `-- age key Secret
```

### Controller components

| Component | Responsibility |
| --- | --- |
| Source reconciliation | Creates and updates the Flux `GitRepository` for the Application repository. |
| Artifact inspection | Downloads the Flux artifact, verifies its digest, and calculates the configuration and source hashes. |
| Config pipeline | Turns `.kalp/kalp.yaml` and decrypted secrets into a workload plan. |
| Manifest reconciliation | Validates `.kalp/manifests` and manages a Flux `Kustomization` for them. |
| Build controller | Creates build Jobs, observes build results, and records status on the owned `Build` resource. |
| Workload apply | Applies generated resources with server-side apply, prunes old resources, and updates built image tags. |
| ApplicationKey controller | Creates application namespaces and age key Secrets for cluster-scoped `ApplicationKey` resources. |

### Reconciliation flow

See [Controller](docs/controller.md) for the full reconcile flow.

1. The Application controller loads the Application private key when the key Secret exists.
2. It creates or updates the owned Flux `GitRepository` and waits for a ready artifact.
3. When the artifact revision differs from `status.processedRevision`, or when drift repair is needed, it downloads the artifact snapshot and validates configuration.
4. For a new revision, it validates `.kalp/manifests`, derives build units from `kalp://build` workloads, and calculates the build hash from the source hash, registry, and resolved build unit settings.
5. If build units exist, it creates or updates the owned `<application>-build` Build resource and waits for a ready result. If no build units exist, it deletes the owned Build.
6. It plans and applies generated workloads when the configuration hash changed, drift was detected, or the build hash changed.
7. It reconciles the Flux `Kustomization` for raw manifests.
8. On success, it sets `Ready=True`. For a new revision, it records `status.processedRevision`.

### Config pipeline

1. Decrypts `.kalp/secrets.enc.yaml` with SOPS and the Application private key when the file exists.
2. Loads `.kalp/kalp.yaml` and secret groups. Unknown non-manifest `.kalp` files are rejected.
3. Validates workloads, volumes, configuration values, secrets, and overrides.
4. Resolves environment overrides from `spec.environment`.
5. Renders ConfigMaps, Secrets, PVCs, Deployments, StatefulSets, workload Jobs, Services, and Ingresses with server-side apply and fingerprints.
6. Deletes older config-managed resources whose configuration hash does not match the current hash or whose built-image Job has an older build ID.

### Build pipeline

1. The Application controller creates or updates one `Build` resource named `<application>-build`.
2. The Build spec contains the artifact URL and digest, build hash, registry image repositories, and build units.
3. The Build controller creates one build Job per build unit. The Build owns the Jobs.
4. Each Job downloads the artifact in an init container, verifies its digest, and extracts it into the build workspace.
5. A unit uses rootless BuildKit when its Dockerfile exists. Otherwise, it uses Cloud Native Buildpacks with a Docker daemon sidecar container.
6. The Build controller cancels unfinished Jobs from an older build hash before starting new Jobs.
7. The Build controller writes `Ready`, `Building`, or `Failed` in Build status.
8. The Application waits for Build readiness. Failed builds set `Ready=False` with reason `BuildFailed` and block workload apply.
9. When Build is ready, the workload plan uses the new build hash, and old built-image workload Jobs are pruned.

### Resource ownership

The Application owns its Flux `GitRepository`, Flux `Kustomization`, `<application>-build` Build resource, key Secret, and generated Kubernetes resources. Each Build owns its build Jobs. Kubernetes garbage collection removes owned resources when the parent is deleted.

Flux applies, prunes, and corrects drift for raw manifests under `.kalp/manifests/`.

The controller uses labels such as `kalp.io/application`, `kalp.io/workload`, `kalp.io/managed-by`, `kalp.io/config-hash`, `kalp.io/build-image`, `kalp.io/component`, and `kalp.io/build-id` to find and organize resources.

## Kubernetes API

Kalp has no custom HTTP API server. Clients use the Kubernetes API with kubeconfig.

- `ApplicationKey` is a cluster-scoped request for an application namespace and age key pair.
- `Application` and `Build` are Kalp custom resources.
- SOPS secrets are decrypted and encrypted by the CLI with the key Secret.
- `kalp logs` queries Loki through the Kubernetes API service proxy.
- Kubernetes RBAC controls access to all resources and operations.
