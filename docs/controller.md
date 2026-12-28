# Controller

The Application controller is `ApplicationReconciler`. Controller-runtime adds an Application namespace and name to the work queue when a watched object changes, then calls `Reconcile`.

The controller watches:

- the `Application` itself
- owned `GitRepository` objects
- owned `Kustomization` objects
- owned typed resources managed by the config pipeline for drift detection

## Reconcile flow

### 1. Fetch the Application

`Reconcile` reads the Application by namespace and name.

If it is not found, the controller stops.

### 2. Observe builds and load the private key

The controller calls `observeBuild` to check for a successful build Job, then `loadPrivateKey` to read the Application key Secret.

These steps are currently listed for flow context. Their internal behavior is not covered here.

If `observeBuild` changes `status.buildHash`, the controller updates Application status.

### 3. Sync workload images

The controller updates Deployments, StatefulSets, and build-backed Jobs that use `kalp://build`.

### 4. Ensure the GitRepository and Kustomization

The controller derives the `GitRepository` name from the repository URL and branch. It creates or updates the owned `GitRepository` with:

- repository URL
- branch reference
- one-minute interval
- optional Secret reference
- Application owner reference

An invalid repository URL or ownership conflict stops reconciliation with a status condition.

The controller also creates or updates an owned Flux `Kustomization` when the Application uses raw manifests. The Kustomization points to `./.kalp/manifests` in the same `GitRepository` and targets the Application namespace. When the manifests directory is removed, the controller deletes the Kustomization.

### 5. Wait for an artifact

The controller checks whether the `GitRepository` has a Ready artifact for its current generation.

If no artifact is ready, it logs that it is waiting and stops. A later GitRepository status update triggers another reconcile.

### 6. Handle a new artifact revision

When `status.processedRevision` differs from the Git artifact revision, the controller downloads the artifact and validates `.kalp/manifests`.

The configuration pipeline runs when the configuration hash changed. The configuration hash covers `kalp.yaml` and `secrets.enc.yaml`.

When the build hash differs, the controller starts a build Job. If the build Job cannot start yet, reconciliation stops without recording the new revision.

The controller updates `status.hasManifests` and the Kustomization when the manifests directory appears or disappears.

When configuration, manifest, and build handling are complete, the controller records the artifact revision in status.

If `status.processedRevision` already matches the artifact revision, the controller stops.
