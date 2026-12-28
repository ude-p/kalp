# Kalp

Kalp is a Kubernetes controller for deploying applications from Git repositories. It uses Flux to fetch source artifacts and apply raw manifests, reads the `.kalp` configuration, applies generated Kubernetes resources, builds container images, and exposes an API for application secrets and logs.

## Features

- Watches Kalp Application resources and reconciles their Git source, configuration, builds, and Kubernetes workloads.
- Builds with BuildKit when the repository contains a `Dockerfile`, or with Cloud Native Buildpacks otherwise.
- Uses registry-backed build caches.
- Applies ConfigMaps, Secrets, PVCs, Deployments, StatefulSets, Jobs, Services, and Ingresses from `.kalp/kalp.yaml`.
- Delegates raw Kubernetes manifests in `.kalp/manifests/` to a Flux `Kustomization`.
- Supports SOPS-encrypted secrets in `.kalp/secrets.enc.yaml` and decrypts them with the Application private key.
- Queries Fluent Bit and Loki logs through the Kalp API.
- Uses leader election so only one controller replica reconciles resources.

## Architecture

Kalp runs the controller and API server in the same manager process. The Application controller coordinates source resolution, configuration reconciliation, image builds, and workload image updates.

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
        +--> Build pipeline
        |      source artifact -> container image
        |
        +--> Image sync
               successful build -> workload images

API server (:8090)
        |-- application keys
        |-- secret decryption
        `-- logs from Loki
```

### Controller components

| Component | Responsibility |
| --- | --- |
| Source reconciliation | Creates and updates the Flux `GitRepository` for the Application repository. |
| Artifact inspection | Downloads the Flux artifact, verifies its digest, and calculates the configuration and build hashes. |
| Config pipeline | Turns `.kalp/kalp.yaml` and decrypted secrets into generated Kubernetes resources. |
| Manifest reconciliation | Validates `.kalp/manifests` and manages a Flux `Kustomization` for them. |
| Build pipeline | Creates build Jobs that push application images to the configured registry. |
| Image sync | Updates workload images after a build succeeds. |
| API server | Creates application namespaces and keys, decrypts application secrets, and serves logs. |

### Reconciliation flow

See [Controller](docs/controller.md) for the full reconcile flow.

1. The controller checks completed build Jobs and records the latest successful build hash in Application status.
2. It loads the Application private key when the key Secret exists.
3. It updates workloads that use `kalp://build`. Deployments and StatefulSets receive the new image. Build-backed Jobs are replaced with a new Job for the new image.
4. It creates or updates the Flux `GitRepository` and waits for a ready artifact. It also creates or updates an owned Flux `Kustomization` when raw manifests exist.
5. When the artifact revision differs from `status.processedRevision`, it downloads the artifact and validates `.kalp/manifests`. The configuration hash covers `kalp.yaml` and `secrets.enc.yaml`. The build hash covers regular files outside `.kalp/`, including the root `Dockerfile`.
6. If the configuration hash differs, it runs the config pipeline.
7. If the build hash differs, it starts a build Job.
8. It records the processed revision after configuration, manifest, and build handling complete.

### Config pipeline

1. Decrypts `.kalp/secrets.enc.yaml` with SOPS and the Application private key when the file exists.
2. Loads `.kalp/kalp.yaml` and secret groups. Unknown non-manifest `.kalp` files are rejected.
3. Validates workloads, volumes, configuration values, secrets, and overrides.
4. Resolves environment overrides from `spec.environment`.
5. Applies ConfigMaps, Secrets, PVCs, Deployments, StatefulSets, Jobs, Services, and Ingresses.
6. Deletes older config-managed resources whose configuration hash does not match the current hash.

### Build pipeline

1. Creates a build Job owned by the Application. The Job name is derived from the Application name and build hash.
2. Downloads the artifact in an init container, verifies its digest, and extracts it into the build workspace.
3. Uses rootless BuildKit when the repository has a root `Dockerfile`. Otherwise, it uses Cloud Native Buildpacks with a Docker daemon sidecar container.
4. Uses stable registry cache references for each Application and build mode.
5. Cancels an older active build Job when a newer build hash appears. The new Job starts after the old Job is deleted.
6. When a build Job succeeds, the controller records its build hash in Application status and updates the workload images.

### Resource ownership

The Application owns its Flux `GitRepository`, Flux `Kustomization`, build Jobs, key Secret, and generated Kubernetes resources. Kubernetes garbage collection removes owned resources when the Application is deleted.

Flux applies, prunes, and corrects drift for raw manifests under `.kalp/manifests/`.

The controller uses labels such as `kalp.io/application`, `kalp.io/workload`, `kalp.io/managed-by`, `kalp.io/config-hash`, `kalp.io/build-image`, `kalp.io/component`, and `kalp.io/build-id` to find and organize resources.

## API

The API server listens on `:8090` and runs on every manager replica.

- `GET /v1/namespaces/{namespace}/applications/{name}/logs`
- `POST /v1/namespaces/{namespace}/applications/{name}/secrets/decrypt`
- `POST /v1/applications/{application}/environments/{environment}/init`
- `POST /v1/applications/{application}/environments/{environment}/key`

The API server requires a Kubernetes bearer token for each request. `TokenReview` authenticates the caller. `SubjectAccessReview` checks whether the caller can access the requested Application or Secret. The logs endpoint queries Loki by namespace, Application, component, workload, build ID, time range, and tail limit.
