# SchemaAtlas — Unified Database Portal

**Version 0.1.1** · The chart and application share one version. The default chart starts one restricted, read-only portal with a retained PVC. It installs no database, cluster role, SCC, public ingress or default password.

## Prerequisites

Prepare a namespace, a default storage class or existing claim, trusted TLS and an image available to all eligible nodes. The examples use Bash, Helm 3 or 4 and a local Kind image. Use your approved registry mirror and pinned digest elsewhere. Do not reuse the name or namespace of your Mongo Portal release.

| Secret | Required keys | Purpose |
|---|---|---|
| atlas-users | users.json | Account map. Each value has Role and a bcrypt Hash with cost 10–14. Create through a secret manager. |
| atlas-tls | tls.crt and tls.key | PEM chain and matching server key valid for the access hostname |
| atlas-metadata | url | HA only. Dedicated PostgreSQL URI with sslmode=verify-full and a dedicated database owner |
| One reader per connection | username and password | Only the minimum privileges required by that database |

No credentials belong in values, source control or Helm arguments. Mount the four Secret types in the release namespace. The portal reads credential files on new requests. Rotate server TLS and metadata connections by rollout. See the operator guide in docs/operations.md for exact boundaries.

## First start with PostgreSQL

From 0.1.1, portal replicas serialize metadata initialization with a transaction-level PostgreSQL advisory lock. Start the HA profile with two replicas directly. Each replica needs access to the same writable database and schema, permission to create the metadata table and permission to call pg_catalog.pg_advisory_xact_lock(bigint). No separate migration job or extra Kubernetes role is required. PostgreSQL releases the lock on commit or rollback. The eight-second startup database timeout still applies.

Keep the same metadata Secret and schema when upgrading. Back up the metadata before upgrading. Existing rows are preserved. Avoid starting 0.1.0 and 0.1.1 together against a new, empty schema because older replicas do not take the lock. The platform operator remains responsible for PostgreSQL availability.

## Install version 0.1.1 from GHCR

Create the Secrets above first, including a TLS certificate trusted by your clients. The default install opens a read-only portal without any configured database targets. The installation does not create a password. For a populated portal supply the reviewed connection list below in a values file.

```bash
chart=oci://ghcr.io/krishnamanaiducloud/schema-atlas
helm upgrade --install schema-atlas "$chart" --version 0.1.1 \
  --namespace schema-atlas --wait --timeout 5m
kubectl -n schema-atlas rollout status deployment/schema-atlas
kubectl -n schema-atlas port-forward service/schema-atlas 18187:8080
```

For the two-replica profile, use two eligible workers and a dedicated PostgreSQL writer. Start with a separate release. Prepare the metadata Secret before installation. Replace site.yaml with your reviewed connection and network settings.

```bash
helm pull oci://ghcr.io/krishnamanaiducloud/schema-atlas --version 0.1.1 --untar
helm upgrade --install atlas-ha ./schema-atlas --namespace schema-atlas \
  -f ./schema-atlas/profiles/ha.yaml -f site.yaml --wait --timeout 5m
kubectl -n schema-atlas rollout status deployment/atlas-ha
```

The production image is `docker.io/mohankrishna999/schema-atlas:0.1.1` for Linux amd64. Verify the image and chart digests with the [release public key](https://raw.githubusercontent.com/krishnamanaiducloud/schema-atlas/0.1.1/cosign.pub). See the [operator guide](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.1/docs/operations.md), [Kind fixtures](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.1/docs/kind.md) and [security boundaries](https://github.com/krishnamanaiducloud/schema-atlas/blob/0.1.1/docs/security.md). Review the live environment separately before admitting production data.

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
