# Controller

Kalp runs three controllers in the manager process:

- `ApplicationReconciler` coordinates the Application lifecycle.
- `build.Reconciler` reconciles owned `Build` resources and build Jobs.
- `applicationkey.Reconciler` reconciles cluster-scoped `ApplicationKey` resources.

## ApplicationKey reconcile flow

`ApplicationKey` is a cluster-scoped request for an application namespace and age key pair.

1. Validate `spec.application` and `spec.environment`.
2. Derive namespace `<application>-<environment>` and Secret `<application>-sops-key`.
3. Make sure that the namespace exists with the Kalp application and environment labels.
4. Reuse an existing valid key Secret and return its public key. If the Secret is missing, generate an age key pair and create the Secret. Do not overwrite an invalid Secret.
5. Set `status.namespace`, `status.secretName`, `status.publicKey`, and the `Ready` condition.

Deleting `ApplicationKey` does not delete the namespace or key Secret. Deleting the namespace deletes the Secret. The Application controller adds the Application owner reference to the key Secret when the Application exists.

The Application controller watches:

- the `Application` itself
- owned `GitRepository` objects
- owned `Kustomization` objects
- owned `Build` objects
- managed typed resources for drift detection

The Build controller watches `Build` objects and their owned Jobs.

## Application reconcile flow

### 1. Fetch the Application and check drift

`Reconcile` reads the Application by namespace and name. If it is not found, the controller stops.

`workload.DriftManager.CheckPending` checks resources recorded by watch events. It compares each live resource fingerprint with the `kalp.io/applied-hash` annotation. A deleted or changed resource sets the `DriftDetected` condition in Application status.

### 2. Load the private key and ensure the GitRepository

`loadPrivateKey` reads the Application key Secret when it exists. The source manager then creates or updates the owned Flux `GitRepository` with:

- repository URL
- branch reference
- one-minute interval
- optional Secret reference
- Application owner reference

An invalid repository URL or ownership conflict sets `Ready=False` and stops reconciliation.

### 3. Wait for an artifact

The source manager checks whether the `GitRepository` has a Ready artifact for its current generation.

If no artifact is ready, the controller logs that it is waiting and stops. A GitRepository status update triggers another reconcile.

### 4. Validate a new revision or repair drift

A new revision exists when the artifact revision differs from `status.processedRevision`.

A drift repair runs when drift is detected and a ready artifact exists.

For either case, the controller downloads the artifact and validates configuration. The configuration hash covers `kalp.yaml` and `secrets.enc.yaml`. The source hash covers regular files outside `.kalp/`. For a new revision, the build hash combines the source hash, registry, and resolved build unit settings, including Dockerfile path, target, image repository, and build mode.

Configuration errors set `Ready=False` and stop reconciliation. The reason is `MissingKey`, `InvalidSecrets`, or `InvalidConfiguration`.

### 5. Reconcile the Build resource

For a new revision only, the controller validates `.kalp/manifests` and derives build units from workloads that use `kalp://build`.

If no build units exist, the controller deletes the owned `<application>-build` Build if it exists and clears `status.buildHash`.

If build units exist, the controller creates or updates the owned `<application>-build` Build. The Build spec contains:

- artifact URL and digest
- build hash
- build units with Dockerfile, target, image repository, and Dockerfile presence

The Application then checks Build status:

- Waiting while `observedGeneration` or `buildHash` does not match the current Build spec.
- `Ready=False` with reason `Failed` sets `Ready=False` with reason `BuildFailed` in Application status and blocks workload apply.
- `Ready=False` with reason `Building` sets `Ready=False` with reason `BuildInProgress`.
- `Ready=True` records the build hash in Application status and continues.

The Build controller owns Job creation, cancellation, observation, and failure reporting. See [Builds](builds.md).

### 6. Apply workloads

The controller plans workloads when one of these is true:

- configuration hash changed
- drift was detected
- build hash changed

The appconfig manager resolves `spec.environment`, renders generated resources, and resolves built image tags with the current build hash. The workload manager applies resources with server-side apply, records fingerprints, and prunes:

- resources with an older configuration version
- built-image workload Jobs with an older build ID

### 7. Reconcile raw manifests

The manifest manager creates or updates the owned Flux `Kustomization` named `kalp-<application>` when the Application has manifests. It points to `./.kalp/manifests` in the same GitRepository and targets the Application namespace.

When the manifests directory is removed, the controller deletes the Kustomization.

### 8. Update status

When the artifact is not ready, the controller stops.

When the revision is not new, the controller sets `Ready=True` and updates status if drift repair or manifest reconciliation changed status.

For a new revision, the controller sets `Ready=True`, records `status.processedRevision`, and updates status.

## Application status

| Field | Meaning |
| --- | --- |
| `processedRevision` | Artifact revision that completed validation, build handling, workload apply, and manifest reconciliation. |
| `configHash` | Configuration hash of the applied workload plan. |
| `buildHash` | Build hash from the latest ready Build applied to workloads. |
| `hasManifests` | Whether the current configuration has raw manifests. |
| `conditions` | `Ready` and `DriftDetected` conditions. |

`Ready` reasons include `InvalidRepositoryURL`, `DuplicateRepository`, `MissingKey`, `InvalidSecrets`, `InvalidConfiguration`, `InvalidBuild`, `BuildInProgress`, `BuildFailed`, and `Ready`.

`DriftDetected` uses reason `ManagedResourceChanged`.
