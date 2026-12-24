# Secrets

Kalp uses one age key pair for each Application. The public key encrypts `.kalp/secrets.enc.yaml` outside the cluster. The private key decrypts it during reconciliation.

## Key storage

Kalp stores the key pair in a Kubernetes Secret named `<application>-sops-key` in the Application namespace, `<application>-<environment>`.

The Secret has two data keys:

- `private-key`: the age private key.
- `public-key`: the age public key.

During reconciliation, the controller reads `private-key` from this Secret to decrypt `.kalp/secrets.enc.yaml`.

The controller also checks the Secret `metadata.ownerReferences`. If the Application is not listed as the controller owner, the controller adds an owner reference to the Application. Kubernetes uses this reference for cleanup, so deleting the Application also deletes the key Secret. This is object ownership for garbage collection. It is not server-side apply field ownership.

## Create or retrieve a key

Initialize the namespace, then create or retrieve the key:

```http
POST /v1/applications/{application}/environments/{environment}/init
Authorization: Bearer <token>
```

The init endpoint creates the namespace `<application>-<environment>` when it does not exist.

Then request the key:

```http
POST /v1/applications/{application}/environments/{environment}/key
Authorization: Bearer <token>
```

The key endpoint creates or reads the key Secret and returns the Application name, namespace, and active public key:

```json
{
  "application": "payments",
  "namespace": "payments-staging",
  "publicKey": "age1pq1..."
}
```

The controller looks for the key Secret named `<Application.metadata.name>-sops-key` in the Application namespace.

The endpoint is idempotent. If the key Secret already exists, it returns the existing public key. The current implementation does not rotate existing keys.

Calling the init and key endpoints requires permission to `create` `applications` in the `kalp.io` API group in the derived namespace.

## Secret file format

The plaintext form of `.kalp/secrets.enc.yaml` is a map from secret group name to key-value pairs:

```yaml
database:
  username: app
  password: change-me

mail:
  api_key: change-me
```

Each top-level group becomes a Kubernetes Secret named `<application>-<group>`. A workload imports a group when it lists the group name under `secrets`:

```yaml
workload:
  api:
    image: kalp://build
    secrets:
      - database
```

The keys in the group become environment variables through `envFrom`.

## Encryption requirements

Encrypt the YAML with SOPS and the Application public key, then save it as `.kalp/secrets.enc.yaml`.

The controller expects:

- A SOPS-encrypted YAML file.
- One SOPS key group.
- An age master key that matches the Application private key.

The controller checks the SOPS integrity code before it uses the decrypted YAML.

Encryption happens on the client. The Kalp API only decrypts.

## Reconciliation

When `.kalp/secrets.enc.yaml` exists, the config pipeline decrypts it before loading the bundle.

If the file exists and the key Secret is missing, the controller sets `Ready=False` with reason `MissingKey`.

If decryption fails, the controller sets `Ready=False` with reason `InvalidSecrets`.

If the decrypted file has invalid YAML or references invalid groups, the controller sets `Ready=False` with reason `InvalidConfiguration`.

After decryption, Kalp creates one Secret per group and applies it with the other configuration resources.

## Decrypt API

The decrypt endpoint accepts the encrypted file as the raw request body:

```http
POST /v1/namespaces/{namespace}/applications/{name}/secrets/decrypt
Authorization: Bearer <token>
Content-Type: application/yaml

<encrypted file>
```

The request body limit is 1 MiB. The response is the decrypted YAML:

```http
HTTP/1.1 200 OK
Content-Type: application/yaml; charset=utf-8
Cache-Control: no-store

database:
  username: app
  password: change-me
```

The endpoint returns:

- `400` when the body is empty or decryption fails.
- `404` when the Application or key Secret does not exist.
- `413` when the body exceeds 1 MiB.

Authorization checks `get` permission on the core `secrets` resource named `<name>-sops-key` in the Application namespace.

## Editing workflow

The client can edit the file with this sequence:

1. Read the local `.kalp/secrets.enc.yaml`.
2. Send the encrypted content to the decrypt endpoint.
3. Open the plaintext in the editor.
4. Encrypt the edited plaintext with the active public key.
5. Write the result to `.kalp/secrets.enc.yaml`.
6. Commit and push the encrypted file.

The API does not provide an encryption endpoint because encryption only needs the public key.

## Access control

The Kubernetes Secret stores the private key for the Application. Anyone who can read that Secret can decrypt the Application secrets. The decrypt endpoint checks access to that Secret through Kubernetes authorization.

Kubernetes Secrets are base64-encoded in the API. Protect them with Kubernetes RBAC and etcd encryption at rest.
