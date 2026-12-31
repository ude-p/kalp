# Secrets

Kalp uses one age key pair for each Application. The public key encrypts `.kalp/secrets.enc.yaml` outside the cluster. The private key decrypts it during reconciliation and local CLI editing.

## Key storage

Kalp stores the key pair in a Kubernetes Secret named `<application>-sops-key` in the Application namespace, `<application>-<environment>`.

The Secret has two data keys:

- `private-key`: the age private key.
- `public-key`: the age public key.

During reconciliation, the controller reads `private-key` from this Secret to decrypt `.kalp/secrets.enc.yaml`.

The Application controller checks the Secret `metadata.ownerReferences`. If the Application is not listed as the controller owner, the controller adds an owner reference to the Application. Kubernetes uses this reference for cleanup, so deleting the Application also deletes the key Secret. It is not server-side apply field ownership.

## Create or retrieve a key

Create a cluster-scoped `ApplicationKey` with kubeconfig:

```yaml
apiVersion: kalp.io/v1alpha1
kind: ApplicationKey
metadata:
  name: payments-staging
spec:
  application: payments
  environment: staging
```

The ApplicationKey controller:

1. Creates the namespace `<application>-<environment>` when it does not exist.
2. Adds the `kalp.io/application` and `kalp.io/environment` labels.
3. Creates `<application>-sops-key` with an age key pair when the Secret does not exist.
4. Writes the public key to `status.publicKey`.
5. Sets the `Ready` condition.

The request is idempotent. If the Secret already exists, the controller returns the existing public key. The current implementation does not rotate existing keys.

Deleting `ApplicationKey` does not delete the namespace or the key Secret. Deleting the namespace deletes the Secret.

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

Encryption and decryption happen on the client. The controller only decrypts during reconciliation.

## Reconciliation

When `.kalp/secrets.enc.yaml` exists, the config pipeline decrypts it before loading the bundle.

If the file exists and the key Secret is missing, the controller sets `Ready=False` with reason `MissingKey`.

If decryption fails, the controller sets `Ready=False` with reason `InvalidSecrets`.

If the decrypted file has invalid YAML or references invalid groups, the controller sets `Ready=False` with reason `InvalidConfiguration`.

After decryption, Kalp creates one Secret per group and applies it with the other configuration resources.

## CLI workflow

`kalp sops key` creates or reads the `ApplicationKey` resource and prints `status.publicKey`.

`kalp sops edit` does the following:

1. Reads the key Secret with kubeconfig.
2. Decrypts `.kalp/secrets.enc.yaml` locally with the private key.
3. Opens the plaintext in the editor.
4. Encrypts the edited plaintext locally with the active public key.
5. Writes the result to `.kalp/secrets.enc.yaml`.

Commit and push the encrypted file.

## Access control

The Kubernetes Secret stores the private key for the Application. Anyone who can read that Secret can decrypt the Application secrets. Kubernetes RBAC controls access to the Secret.

Kubernetes Secrets are base64-encoded in the API. Protect them with Kubernetes RBAC and etcd encryption at rest.
