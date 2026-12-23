# Builds

Kalp builds an image when the repository build hash changes. The build hash covers every regular file outside `.kalp/`, including the root `Dockerfile`. Any change to those files changes the build hash.

## Build output

Kalp pushes the built image to:

```text
<registry>/<application>:<build hash>
```

The registry comes from `Application.spec.registry`. The Application name comes from `metadata.name`.

Kalp keeps two stable cache references per Application:

```text
<registry>/<application>-cache:buildkit
<registry>/<application>-cache:buildpacks
```

The build hash is not part of the cache tags, so new builds can reuse earlier layers and packages.

## Build mode

Kalp checks for a file named `Dockerfile` at the repository root.

- When the root `Dockerfile` exists, the build uses BuildKit.
- When no root `Dockerfile` exists, the build uses Cloud Native Buildpacks.

A `Dockerfile` in a subdirectory does not change the build mode.

## Build Job

Kalp creates one Kubernetes Job for a build. The Job name is `kalp-build-<hash>`, derived from the Application name and build hash. The Application owns the Job.

The Job has these labels:

- `kalp.io/application`: the Application name.
- `kalp.io/component=build`: the build component.
- `kalp.io/build-id`: the first 16 characters of the build hash.

The Job also has the `kalp.io/build-hash` annotation with the full build hash.

### Artifact download

The build Pod starts with a `download` init container. It does the following:

1. Downloads the Flux artifact URL.
2. Checks the SHA-256 digest.
3. Extracts the archive into `/workspace`.

The controller downloads the same artifact during reconciliation to calculate the hashes. The build Job downloads it again because it runs in a separate Pod.

### Registry credentials

The build Pod mounts a Docker configuration Secret when it exists:

```text
Secret name: <application>-docker-config
Secret key:  .dockerconfigjson
Mount path:  /run/secrets/docker/config.json
```

The Secret volume is optional. A registry that requires authentication needs this Secret with type `kubernetes.io/dockerconfigjson`.

## BuildKit mode

When the root `Dockerfile` exists, Kalp runs BuildKit.

BuildKit builds the Dockerfile context in `/workspace` and pushes the target image. It imports and exports the registry cache:

```text
--import-cache type=registry,ref=<registry>/<application>-cache:buildkit
--export-cache type=registry,ref=<registry>/<application>-cache:buildkit,mode=max,ignore-error=true
```

The BuildKit container runs as user and group `1000`. It uses the unconfined seccomp and AppArmor profiles and starts with `--oci-worker-no-process-sandbox`.

The build workspace is read-only in the BuildKit container. BuildKit writes its internal state to an `emptyDir` volume.

## Buildpacks mode

When no root `Dockerfile` exists, Kalp runs Cloud Native Buildpacks with `pack`.

The Pod has two relevant containers:

- A Docker daemon sidecar container. It runs as a restartable init container with `restartPolicy: Always` and `privileged: true`. Docker listens on `tcp://127.0.0.1:2375` without TLS. A startup probe checks `docker info`.
- A `pack` container. It uses `DOCKER_HOST=tcp://127.0.0.1:2375`, builds with `paketobuildpacks/builder-jammy-base`, publishes the image, and uses the Buildpacks cache image.

The Buildpacks path requires the cluster to allow privileged build Pods.

## Concurrent builds

Kalp uses the latest build hash. It lists active build Jobs owned by the Application.

If an active Job has the same build hash, the controller waits. If an active Job has a different build hash, the controller deletes it with foreground propagation and waits for deletion. It starts the new build Job after the old Job is removed.

A new build hash therefore cancels an older active build. Completed and failed Jobs are not treated as active.

## Build result

The controller observes successful build Jobs. It finds the newest successful Job owned by the Application, reads its `kalp.io/build-hash` annotation, and stores that value in `Application.status.buildHash`.

The controller currently records successful builds only. It does not write a build failure reason to Application status.

## Workload image updates

After a build hash is recorded, `syncBuildImages` updates workloads that use `kalp://build`.

For Deployments and StatefulSets, Kalp finds resources with these labels:

```text
kalp.io/application=<application>
kalp.io/managed-by=config
kalp.io/build-image=true
```

It reads the workload name from `kalp.io/workload` and patches the container with that name to use the built image.

For a workload Job, Kubernetes does not allow changes to `spec.template` after creation. Kalp creates a new Job with the same template, updates the image and build ID, and deletes the old Job with foreground propagation.

The new workload Job name includes the Application name, workload name, configuration version, and build ID. A new successful build therefore creates a new workload Job.
