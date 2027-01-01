# SchemaAtlas — Unified Database Portal

**Version 0.1.3** · The chart and application share one version. The default chart starts one restricted, read-only portal with a retained PVC. It installs no database, cluster role, SCC, public ingress or default password.

## Prerequisites

Prepare a namespace, a default storage class or existing claim, trusted TLS and an image available to all eligible nodes. The examples use Bash, Helm 3 or 4 and a local Kind image. Use your approved registry mirror and pinned digest elsewhere. Do not reuse the name or namespace of your Mongo Portal release.

| Secret | Required keys | Purpose |
|---|---|---|
| atlas-users | users.json | Account map. Local entries require Role and a bcrypt Hash with cost 10–14. Enrolled accounts also use TOTP. For SSO-only access use the client-secret key instead of users.json. Create through a secret manager. |
| atlas-tls | tls.crt and tls.key | PEM chain and matching server key valid for the access hostname |
| atlas-metadata | url | HA only. Dedicated PostgreSQL URI with sslmode=verify-full and a dedicated database owner |
| One reader per connection | username and password | Only the minimum privileges required by that database |

No credentials belong in values, source control or Helm arguments. Mount the four Secret types in the release namespace. The portal reads credential files on new requests. Rotate server TLS and metadata connections by rollout. See the operator guide in docs/operations.md for exact boundaries.

## First start with PostgreSQL

Starting with 0.1.3, a terminating pod fails readiness and keeps accepting traffic for six seconds while Kubernetes propagates endpoint changes. The HTTP server then allows active handlers up to 25 seconds to finish, inside the chart’s 40-second grace period. HA requires a replacement to remain ready for five seconds before continuing. Separate workers can roll one replica at a time. Single-instance storage still uses Recreate and has an interruption.

**First upgrade from 0.1.2 or earlier** — Older binaries stop immediately. Schedule a maintenance window or shift traffic to a parallel, independently verified deployment. Rolling back to those versions reintroduces the old behavior. Preserve your reviewed overlays, especially the metadata Secret, security IDs, claim and service account. To move from a managed account to an existing account, set `serviceAccount.create=false` and `serviceAccount.name` to the existing account. When unnamed, 0.1.3 explicitly selects the namespace default with API token mounting disabled. Verify both replicas and run a read before proceeding.


From 0.1.1, portal replicas serialize metadata initialization with a transaction-level PostgreSQL advisory lock. Start the HA profile with two replicas directly. Each replica needs access to the same writable database and schema, permission to create the metadata table and permission to call pg_catalog.pg_advisory_xact_lock(bigint). No separate migration job or extra Kubernetes role is required. PostgreSQL releases the lock on commit or rollback. The eight-second startup database timeout still applies.

Keep the same metadata Secret and schema when upgrading. Back up the metadata before upgrading. Existing rows are preserved. Avoid starting 0.1.0 and 0.1.1 together against a new, empty schema because older replicas do not take the lock. The platform operator remains responsible for PostgreSQL availability.

## Install version 0.1.3 from GHCR

Create the Secrets above first, including a TLS certificate trusted by your clients. The default install opens a read-only portal without any configured database targets. The installation does not create a password. For a populated portal supply the reviewed connection list below in a values file.

```bash
chart=oci://ghcr.io/krishnamanaiducloud/schema-atlas
helm upgrade --install schema-atlas "$chart" --version 0.1.3 \
  --namespace schema-atlas --wait --timeout 5m
kubectl -n schema-atlas rollout status deployment/schema-atlas
kubectl -n schema-atlas port-forward service/schema-atlas 18187:8080
```

For the two-replica profile, use two eligible workers and a dedicated PostgreSQL writer. Start with a separate release. Prepare the metadata Secret before installation. Replace site.yaml with your reviewed connection and network settings.

```bash
helm pull oci://ghcr.io/krishnamanaiducloud/schema-atlas --version 0.1.3 --untar
helm upgrade --install atlas-ha ./schema-atlas --namespace schema-atlas \
  -f ./schema-atlas/profiles/ha.yaml -f site.yaml --wait --timeout 5m
kubectl -n schema-atlas rollout status deployment/atlas-ha
```

The production image is `docker.io/mohankrishna999/schema-atlas:0.1.3` for Linux amd64. Verify the image and chart digests with the [release public key](https://raw.githubusercontent.com/krishnamanaiducloud/schema-atlas/0.1.3/cosign.pub). See the [operator guide](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.3/docs/operations.md), [Kind fixtures](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.3/docs/kind.md) and [security boundaries](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.3/docs/security.md). Review the live environment separately before admitting production data.

## Choose a local build profile

From the repository root, after preparing Secrets and loading the local candidate into Kind, use the following commands. Replace the context and namespace with your isolated targets. The included **demo launcher** provisions synthetic readers separately. Production deployments must use real certificates and reviewed external service names.

```bash
export KUBECONFIG=/path/to/your/kubeconfig
kubectl config current-context
chart=./charts/schema-atlas
common=(--namespace schema-atlas --wait --timeout 5m --set image.repository=local/schema-atlas --set image.tag=release-check --set image.pullPolicy=Never)

# One portal, one retained claim. Configure a real warehouse-reader Secret first.
helm upgrade --install atlas "$chart" "${common[@]}" -f profiles/single.yaml -f profiles/external.yaml

# Alternative installation. Use a separate namespace or release and a dedicated metadata database.
helm upgrade --install atlas-ha "$chart" "${common[@]}" -f profiles/ha.yaml -f profiles/external.yaml

# Access an HTTPS endpoint with a certificate whose SANs include localhost.
kubectl -n schema-atlas port-forward service/atlas 18187:8080
```

Open https://localhost:18187/ using your trusted lab CA. For the private demo follow docs/kind.md and its separate namespace. Use `profiles/demo.yaml` only after creating all four synthetic services and their readers. The demo permits internal cleartext database transport, uses a dedicated identity Secret and labels results synthetic. It cannot be mixed with production targets in a release.

## Select your deployment environment

Overlay one platform file, one size profile and one data-source profile with repeated `-f` options. Place customer values last. Helm replaces an entire list when overridden.

| Overlay | Operational requirements | Evidence |
|---|---|---|
| profiles/kind.yaml | Load the same image on all eligible workers. HA needs two schedulable workers. | Live local Kind |
| profiles/kubernetes.yaml, profiles/minikube.yaml, profiles/k3s.yaml | Select a default StorageClass or existing claim. Use single mode on one node. | Rendered |
| profiles/openshift.yaml | Omits fixed UID, group and fsGroup. Use namespace-assigned IDs and SCC-compatible storage. No custom SCC. | Rendered, arbitrary UID tested on Kind |
| profiles/rancher.yaml | Deploy to the selected downstream Kubernetes cluster and set its ingress class. | Rendered |
| profiles/gke.yaml, profiles/aks.yaml, profiles/eks.yaml | Use provider-specific CSI, certificates, egress rules and a tested HA writer. | Rendered |

## Choose the workload size

| Profile | Deployment | Requirements |
|---|---|---|
| `minimal.yaml` | One replica, no targets | Identity, TLS and persistent storage |
| `single.yaml` | One replica with Recreate | Retained PVC or the named existing claim |
| `ha.yaml` | Two replicas with strict anti-affinity | Two eligible workers and one shared PostgreSQL writer endpoint |
| `ha-three.yaml` | Three replicas with preferred spreading | Shared writer. Set `separateWorkers=true` to require three distinct hosts |
| `constrained.yaml` | Overlay with 250m CPU, 128Mi memory, 50 rows and 3-second reads | Validate actual load and adjust limits |

Unpack the versioned chart once. For example, the following command adds a capacity overlay to a two-replica deployment.

```bash
helm upgrade --install atlas ./schema-atlas -n schema-atlas \
  -f ./schema-atlas/profiles/kubernetes.yaml \
  -f ./schema-atlas/profiles/ha.yaml \
  -f ./schema-atlas/profiles/constrained.yaml \
  -f site.yaml --wait --timeout 5m
```

Set `metadataSecret` to your existing metadata Secret. This chart never deploys a PostgreSQL server. Use the same dedicated writable endpoint and schema across all replicas. To reuse a retained single-instance volume, set `persistence.existingClaim` to the original claim in the same namespace. A claim cannot be shared across portal writers.

Use `serviceAccount.name` for an existing account or set `serviceAccount.create=true` and configure `serviceAccount.annotations` on a new one. No Role, cluster-wide permissions or API token are granted. Annotations alone do not implement provider IAM authentication. For cert-manager with ingress-shim, configure `ingress.annotations` and the matching TLS Secret. Wait for the certificate before checking readiness. For External Secrets, arrange for the controller to populate the named Secrets before installation. The chart does not install either controller or Gateway API resources.

## Customize

```yaml
connections:
  - id: warehouse
    type: postgres
    database: warehouse
    host: db.example.internal
    port: 5432
    tls: true
    environment: Production
    secret: warehouse-reader
    availableToAdd: true
    rows: 50
    timeoutMs: 2500
    mask: [full_name, account_id]
```

Use `postgres`, `mongodb`, `mariadb`, `mysql`, `redis` or `valkey`. See the evidence table for actual test coverage. MongoDB uses the configured database as authSource. Redis uses the database field as its exact key prefix. A staged target becomes available to administrators for activation. A non-staged entry is immediately active. Only use names and ports controlled by your organization.

- `limits.rows` caps all connections at 1–500 rows. `limits.timeoutMs` sets 100–10000 ms. `limits.slowMs` sets the portal slow-read threshold. Keep per-connection ceilings conservative.
- `auth.sessionSeconds`, `retention.events` and `retention.days` control expiry. Session lifetime is absolute. Backups are managed by your database or CSI operator. No in-chart backup controller is installed.
- `metadataSecret` is mandatory with more than one replica. Do not switch data stores on a running installation without a separate migration and validation. HA uses rolling updates, a PDB and hostname anti-affinity when `separateWorkers` is enabled.
- `security`, `resources`, `persistence`, `serviceAccount.name` and `topologySpread` are configurable. No automatic API token mount or database write role is granted.
- `networkPolicy.enabled` defaults off. If enabled, define explicit ingress and egress, including DNS, approved databases and the metadata writer. Empty lists deny traffic on enforcing CNIs. Verify policy enforcement separately.
- `ingress.enabled` requires `ingress.host`. Use HTTPS to the backend. The supplied annotation targets NGINX. Configure upstream certificate verification and equivalent settings for your ingress controller.

Use `helm history` to record the previous revision. Take a verified backup before upgrades. Use `helm rollback RELEASE REVISION -n NAMESPACE --wait` only with a compatible schema and matching Secret references. Retained claims can be explicitly reattached using `persistence.existingClaim`. Helm rollback does not rewind database contents.

SchemaAtlas is independent software and has no database-vendor affiliation.

## Packaged overlays

The chart contains a copy of every profile under profiles/. Unpack the chart before passing one of these files with -f. The extra-demo overlay is reserved for the optional isolated MySQL and Valkey lab. It requires their preprovisioned services and Secrets. It replaces the default demo connection list.

## Identity and connection settings

Use the following settings with 0.1.3. Before rolling back to 0.1.0 or 0.1.1, restrict access and revoke sessions. Older binaries do not enforce TOTP or OIDC. Never roll back an SSO-only deployment without a tested recovery account.

### Local login and rotation

The existing identity Secret mounts `users.json`, a map of account names to `Role`, bcrypt `Hash` (cost 10–14) and `TOTP`. For each enrolled local account, generate an individual random 160-bit authenticator seed encoded as 32 uppercase Base32 characters. Provision it privately through your identity administrator and a secret manager before upgrading. Use a six-digit SHA-1 authenticator on a 30-second interval. Keep node time synchronized. Each code is accepted once within its interval across replicas. An enrolled account always requires its code. The default `auth.requireTOTP: false` preserves existing bcrypt accounts during migration. After every user has enrolled, set `auth.requireTOTP: true`. Pods fail readiness for missing or malformed seeds under that policy. Keep an administrator recovery procedure outside the portal.

Sign in using the account name, password and current authenticator code. The service issues an HTTP-only, same-site session. Five failed attempts per account within a minute trigger throttling. For a reset, the administrator replaces the hash and, when needed, the seed in the central Secret. Wait for every pod's projected files to update. A changed hash, seed or role invalidates matching local sessions. Self-service resets are unavailable. Never put credentials in Helm flags, chart values, logs or chat.

### Single sign-on

Use one OIDC issuer per deployment. Configure a confidential web application with authorization code flow, PKCE S256 and an exact HTTPS redirect to `/auth/callback`. Mount the client secret under `client-secret` in `auth.existingSecret`. No client secret belongs in the values file. Use an issuer that supports discovery and HTTPS endpoints. Ensure the registered host matches the portal's request Host and that the portal serves TLS. Restrict egress to the provider and approved database destinations.

```yaml
auth:
  existingSecret: atlas-identity
  sessionSeconds: 1800
  identity:
    issuer: https://id.example.org/realms/platform
    clientID: schema-atlas
    redirectURL: https://portal.example.org/auth/callback
    scopes: [profile, groups]
    groupsClaim: groups
    groups:
      db-readers: viewer
      db-operators: operator
      db-admins: admin
    requireMFA: true
    disableLocal: true
```

Use the issuer advertised by your tenant. For Okta use the configured authorization server. For Microsoft Entra ID use a tenant-specific issuer and map object IDs. For Keycloak use the realm issuer. Auth0 and Google Workspace must expose a signed, supported group claim through their configured issuer or a broker. Standard Google identity tokens alone do not supply Workspace group membership. Configure scopes for the provider. Group membership must be a string array in the ID token. Access is denied without an exact match. Multiple matches grant the highest explicitly assigned role. When MFA enforcement is on, the signed `amr` claim must include `mfa`. Configure MFA at the provider. Missing claims fail closed. Changes in provider group membership take effect on a new login. Existing sessions expire within the shorter of the ID token lifetime and the configured session limit. Portal sign-out ends the portal session only.

Test a mapped account and an unmapped account in a disposable environment before enforcing SSO. With local access disabled, an IdP outage prevents new logins. Recover by restoring the IdP or by an authorized Helm rollback to a tested profile. The application never automatically falls back to password login. Mock discovery, signed tokens, the authorization callback, replay defense, role mapping and outage behavior were tested locally. Live tenant integrations are unverified. SAML is planned.

### Secret-mounted connection URIs

Use the existing `connections` list. The administrator approves the engine, host, port and database separately from the credential. With `uri: true`, put the connection string under the `uri` key in a dedicated Secret. Supply the exact approved destination and percent-encode the user and password. If `uri` is false, mount separate `username` and `password` keys instead. Never place a connection string in the list.

```yaml
connections:
  - id: inventory
    type: postgres
    host: inventory.db.example.org
    port: 5432
    database: inventory
    environment: Production
    secret: inventory-reader
    uri: true
    tls: true
    customCA: true
    clientCert: false
    public: false
    mask: [email]
```

| Engine | Accepted URI schemes | Restrictions |
|---|---|---|
| PostgreSQL | postgres, postgresql | Database path must match. Only verify-full is accepted when sslmode is specified. |
| MongoDB | mongodb, mongodb+srv | Single approved host. SRV requires TLS and no explicit port. Optional authSource. No arbitrary driver overrides. |
| MySQL, MariaDB | mysql, mariadb | Match the engine and database. No multi-statement options. |
| Redis, Valkey | redis, rediss, valkey, valkeys | Database 0 only. Use rediss or valkeys with TLS. |

For a private CA, mount `ca.crt` with `customCA: true`. For mutual TLS, provide `tls.crt` and `tls.key` with `clientCert: true`. Both require TLS. The app checks resolved numeric addresses and uses private IPs by default. Prefer VPC peering, PrivateLink, private endpoints or an approved VPN. For public services explicitly set `public: true`, `tls: true` and narrow `allowedCIDRs` matching every approved node address. Restrict database-side inbound access to the cluster egress address. Review DNS changes and the actual network policy before connecting. URI options cannot weaken certificate checks. The UI flags public endpoints. Connection tests and reads enter the audit log. Server versions are best effort and may be unavailable to restricted readers.

Protocol-compatible endpoints on RDS, Aurora, Cloud SQL, AlloyDB, Azure Database, DigitalOcean Managed Databases, Supabase, Neon, PlanetScale, MongoDB Atlas and managed Redis services require their own qualification. DocumentDB, Cosmos DB and clustered caches can have protocol and topology differences. No managed service was certified. Native SQL Server, Oracle, DynamoDB, BigQuery, Firestore, provider IAM token refresh, Entra database tokens and generic SSH tunnels remain planned. Do not pass unsupported connection options or use administrative credentials.
