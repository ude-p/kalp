# Kubernetes API

Kalp has no custom HTTP API server. All client operations use the Kubernetes API with kubeconfig.

## Custom resources

- `Application` requests an application deployment from a Git repository.
- `Build` requests image builds for an Application.
- `ApplicationKey` requests an application namespace and age key pair.

## ApplicationKey

`ApplicationKey` is cluster scoped. The namespace may not exist when the request is created.

```yaml
apiVersion: kalp.io/v1alpha1
kind: ApplicationKey
metadata:
  name: payments-production
spec:
  application: payments
  environment: production
status:
  namespace: payments-production
  secretName: payments-sops-key
  publicKey: age1pq1...
  conditions:
    - type: Ready
      status: "True"
      reason: Ready
```

The controller derives:

```text
namespace = <application>-<environment>
secret    = <application>-sops-key
```

The controller creates the namespace with these labels:

```text
kalp.io/application=<application>
kalp.io/environment=<environment>
```

The controller creates the age key Secret when it does not exist. If the Secret already exists with valid `private-key` and `public-key` data, the controller returns the existing public key. If the Secret is invalid, the controller sets `Ready=False` and does not overwrite it.

## RBAC

The controller needs permission to manage:

- `applicationkeys.kalp.io`
- `applications.kalp.io` and `builds.kalp.io`
- namespaces
- Secrets
- Flux `GitRepository` and `Kustomization` resources
- generated workloads, Services, Ingresses, Jobs, and PersistentVolumeClaims

Clients need permission to:

- Create and read `ApplicationKey` and `Application` resources.
- Read the key Secret when they need to decrypt secrets locally.
- Use the `services/proxy` subresource in the `logging` namespace for `kalp logs`.

## Logs

`kalp logs` queries Loki through the Kubernetes API service proxy:

```text
GET /api/v1/namespaces/logging/services/http:loki:3100/proxy/loki/api/v1/query_range
```

The Kubernetes API server authenticates the caller and checks RBAC. No Ingress or Kalp API server is needed.

Loki runs with authentication disabled. Anyone with `services/proxy` permission in the `logging` namespace can query all logs in Loki.
