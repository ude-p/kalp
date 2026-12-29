# Builds

Kalp builds an image when the build hash changes. The build hash covers:

- the source hash, which covers every regular file outside `.kalp/`, including Dockerfile contents
- `Application.spec.registry`
- the resolved workload `image.dockerfile`
- the resolved workload `image.target`
- each resolved build unit image repository and build mode

Environment overrides apply before the build hash is calculated, so an override that changes build settings changes the build hash. Non-build workload fields such as replicas, ports, container environment, config, and secrets do not change the build hash.

## Build resource

The Application controller creates or updates one owned `Build` resource for each Application that has build units. The resource name is `<application>-build` in the Application namespace.

The Build spec contains:

| Field | Meaning |
| --- | --- |
| `artifact.url` | Flux artifact download URL. |
| `artifact.digest` | Artifact SHA-256 digest. |
| `artifact.revision` | Artifact revision. |
| `buildHash` | Hash of files outside `.kalp/`. |
| `units` | Build units derived from workloads that use `kalp://build`. |

Each build unit contains the unit name, Dockerfile path, optional target, target image repository, and whether the Dockerfile exists in the artifact.

When an Application has no build units, the Application controller deletes the owned Build resource.

## Build output

Kalp pushes each build unit image to:

```text
<registry>/<application>:<build hash>
```

For a unit with a non-default target name:

```text
<registry>/<application>-<target>:<build hash>
```

The registry comes from `Application.spec.registry`. The Application name comes from `metadata.name`.

Each unit uses a stable cache reference:

```text
<image repository>-cache:buildkit
<image repository>-cache:buildpacks
```

The build hash is not part of the cache tags, so new builds can reuse earlier layers and packages.

## Build mode

Build mode is chosen for each build unit.

- When the unit Dockerfile exists in the artifact, the build uses BuildKit.
- When the Dockerfile does not exist and the unit uses the default Dockerfile with no target, the build uses Cloud Native Buildpacks.

If a unit names a missing Dockerfile, or names a target with a missing Dockerfile, configuration validation fails with reason `InvalidBuild`.

## Build Jobs

The Build controller creates one Kubernetes Job for each build unit. The Build owns the Jobs.

The Job name is `kalp-build-<hash>`, derived from the Application name, unit name, and build hash.

The Job has these labels:

- `kalp.io/application`: the Application name.
- `kalp.io/component=build`: the build component.
- `kalp.io/build-id`: the first 16 characters of the build hash.
- `kalp.io/build-name`: the build unit name.

The Job also has the `kalp.io/build-hash` annotation with the full build hash.

### Artifact download

The build Pod starts with a `download` init container. It does the following:

1. Downloads the Flux artifact URL.
2. Checks the SHA-256 digest.
3. Extracts the archive into `/workspace`.

The Application controller downloads the same artifact during reconciliation to calculate hashes. The build Job downloads it again because it runs in a separate Pod.

### Registry credentials

The build Pod mounts a Docker configuration Secret when it exists:

```text
Secret name: <application>-docker-config
Secret key:  .dockerconfigjson
Mount path:  /run/secrets/docker/config.json
```

The Secret volume is optional. A registry that requires authentication needs this Secret with type `kubernetes.io/dockerconfigjson`.

## BuildKit mode

When a unit Dockerfile exists, Kalp runs BuildKit.

BuildKit builds the Dockerfile context in `/workspace` and pushes the target image. It imports and exports the registry cache:

```text
--import-cache type=registry,ref=<image repository>-cache:buildkit
--export-cache type=registry,ref=<image repository>-cache:buildkit,mode=max,ignore-error=true
```

The BuildKit container runs as user and group `1000`. It uses the unconfined seccomp and AppArmor profiles and starts with `--oci-worker-no-process-sandbox`.

The build workspace is read-only in the BuildKit container. BuildKit writes its internal state to an `emptyDir` volume.

## Buildpacks mode

When no unit Dockerfile exists, Kalp runs Cloud Native Buildpacks with `pack`.

The Pod has two relevant containers:

- A Docker daemon sidecar container. It runs as a restartable init container with `restartPolicy: Always` and `privileged: true`. Docker listens on `tcp://127.0.0.1:2375` without TLS. A startup probe checks `docker info`.
- A `pack` container. It uses `DOCKER_HOST=tcp://127.0.0.1:2375`, builds with `paketobuildpacks/builder-jammy-base`, publishes the image, and uses the Buildpacks cache image.

The Buildpacks path requires the cluster to allow privileged build Pods.

## Concurrent builds

The Build controller works with one Build resource per Application. When a new revision changes the Build spec, the controller lists Jobs owned by the Build.

If an unfinished Job has a different build hash, the controller deletes it with foreground propagation and waits for deletion before creating new Jobs. Completed and failed Jobs are not cancelled.

## Build status

The Build controller writes:

| Status field | Meaning |
| --- | --- |
| `observedGeneration` | Build generation processed by the controller. |
| `buildHash` | Build hash of the current Build spec. |
| `images` | Image reference per build unit when the build succeeds. |
| `conditions` | `Ready` condition with reasons `Building`, `Ready`, or `Failed`. |

The Application controller waits until `observedGeneration` and `buildHash` match the current Build spec.

- `Ready=False`, reason `Failed`: Application sets `Ready=False` with reason `BuildFailed` and message from Build. Workload apply does not run.
- `Ready=False`, reason `Building`: Application sets `Ready=False` with reason `BuildInProgress`.
- `Ready=True`: Application records `status.buildHash` and continues to workload apply.

There is no automatic timed retry for a failed Build. A new revision updates the Build spec and starts a new build attempt.

## Workload image updates

The Application controller updates workloads through the normal workload plan. No separate image sync step modifies Deployments or StatefulSets.

When the build hash changes, the workload plan uses the new build hash for workloads that use `kalp://build`:

- Deployments and StatefulSets receive the new image through server-side apply.
- Workload Jobs receive a new Job name that includes the new build ID.
- Workload pruning removes built-image Jobs with an older build ID.

The deployment, StatefulSet, and Service resources remain owned by the Application. The Build controller never patches workload resources.
