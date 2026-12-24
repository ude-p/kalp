# API

Kalp runs its API server in the same manager process as the controller. The server listens on `:8090` over HTTP and runs on every manager replica.

## Authentication

Every request must include a Kubernetes bearer token:

```http
Authorization: Bearer <token>
```

The middleware sends the token to the Kubernetes `TokenReview` API. When the token is valid, the middleware sends the user, UID, groups, and extra values to the Kubernetes `SubjectAccessReview` API with the required resource attributes.

The API returns:

- `401` when the token is missing or invalid.
- `403` when the caller is authenticated but not authorized.
- `500` when Kubernetes authentication or authorization fails.

## Authorization

| Endpoint | Required Kubernetes permission |
| --- | --- |
| `GET .../logs` | `get` on `kalp.io` resource `applications` with the Application namespace and name. |
| `POST .../secrets/decrypt` | `get` on core resource `secrets` with the Application namespace and the name `<application>-sops-key`. |
| `POST /v1/applications/{application}/environments/{environment}/init` | `create` on `kalp.io` resource `applications` in `<application>-<environment>`. |
| `POST /v1/applications/{application}/environments/{environment}/key` | `create` on `kalp.io` resource `applications` in `<application>-<environment>`. |

## Initialize the application namespace

```http
POST /v1/applications/{application}/environments/{environment}/init
Authorization: Bearer <token>
```

The endpoint has no request body. It derives the namespace name:

```text
<application>-<environment>
```

It creates the namespace when it does not exist and adds these labels:

```text
kalp.io/application=<application>
kalp.io/environment=<environment>
```

Response:

```json
{
  "namespace": "payments-staging"
}
```

The endpoint returns `201` when it creates the namespace and `200` when the namespace already exists with the same labels. It returns `409` when the namespace exists with different labels.

## Application keys

```http
POST /v1/applications/{application}/environments/{environment}/key
Authorization: Bearer <token>
```

The endpoint has no request body. It requires the namespace `<application>-<environment>` to exist and match the application and environment labels.

It creates `<application>-sops-key` when the Secret does not exist. When the Secret exists, it returns the existing public key.

Response:

```json
{
  "application": "payments",
  "namespace": "payments-staging",
  "publicKey": "age1pq1..."
}
```

The endpoint does not create an Application resource.

## Decrypt secrets

```http
POST /v1/namespaces/{namespace}/applications/{name}/secrets/decrypt
Authorization: Bearer <token>
Content-Type: application/yaml
```

The request body is the raw encrypted `.kalp/secrets.enc.yaml` file. The body limit is 1 MiB.

The API verifies that the Application exists, reads the Application private key Secret, and decrypts the SOPS file.

Success response:

```http
HTTP/1.1 200 OK
Content-Type: application/yaml; charset=utf-8
Cache-Control: no-store

database:
  username: app
  password: change-me
```

Error responses:

- `400`: empty body, unreadable body, or decryption failure.
- `404`: Application or key Secret not found.
- `413`: body exceeds 1 MiB.

## Logs

```http
GET /v1/namespaces/{namespace}/applications/{name}/logs
Authorization: Bearer <token>
```

Query parameters:

| Parameter | Default | Meaning |
| --- | --- | --- |
| `component` | `workload` | `workload` or `build`. |
| `workload` | none | Workload name filter for workload logs. |
| `build` | `latest` | Build ID, build hash, or `latest` for build logs. |
| `since` | `1h` | Positive Go duration or RFC3339 timestamp. |
| `tail` | `200` | Number of entries. Values above `1000` are capped at `1000`. |

Examples:

```http
GET /v1/namespaces/production/applications/payments/logs?component=workload&workload=api&since=30m&tail=100
GET /v1/namespaces/production/applications/payments/logs?component=build&build=latest&tail=200
```

For `component=build`, Kalp uses `Application.status.buildHash` when `build=latest`. If no successful build exists, the endpoint returns `404`.

The API queries Loki by the Kubernetes labels `namespace`, `application`, `component`, and optional `workload`. For build logs, it adds a `build_id` filter.

The response uses `Content-Type: application/x-ndjson` and `Cache-Control: no-store`. Each line is one JSON object:

```json
{"timestamp":"2026-01-01T12:00:00Z","stream":"stdout","line":"server started","labels":{"namespace":"production","application":"payments"}}
```

Fields:

- `timestamp`: RFC3339Nano timestamp.
- `stream`: log stream when Kalp can extract it.
- `line`: log content.
- `labels`: Loki labels with non-empty values.
- `buildId`: build ID when the request uses `component=build`.

Error responses:

- `400`: invalid `component`, `since`, or `tail`.
- `404`: Application not found, or no successful build exists for `build=latest`.
- `502`: Loki query failure.
