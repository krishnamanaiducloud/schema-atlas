# SchemaAtlas 0.1.3 · Local verification record

January 1, 2027 · WSL2, one Linux amd64 Kind cluster, two schedulable workers, isolated synthetic namespace. Public certification remains pending. See the [0.1.2 HA advisory](verification-0.1.2.md). Earlier reports cover [0.1.1](verification-0.1.1.md) and [0.1.0](verification-0.1.0.md). Do not transfer an earlier version’s badges or vulnerability report to this candidate.

| Local artifact | SHA-256 digest |
|---|---|
| Image manifest | `sha256:42e59c6bd57be1440d183e94a81136178cedbd7f700a6e7c2c3a83cc610b7f6d` |
| Chart manifest | `sha256:c9773ada72856fafdb6279bd9768679d5faa1524b93f4ca9eee5b07bd40dd2c8` |
| Running image configuration | `sha256:b68ef9e4c9bce95aae712d50174f54bb066fb9cb10d277c7ad5972ae7273b86f` |

## Live tests

| Dimension | Result and scope | Evidence to reproduce |
|---|---|---|
| Installation | PASS · Helm 3.22.2 and 4.3.3. Ten fresh constrained installs across one, two and three replicas. Six upgrade, rollback and reinstall cycles. Zero portal container restarts observed at checkpoints. Retained claims reattached. Shared PostgreSQL started on empty databases. Restricted pods, arbitrary UID 1000123456, group 0, read-only root, no API token and HA disruption budgets. | tests/lifecycle.py |
| Compatibility | PASS · Both clients exercised direct and intermediate upgrades from 0.1.0, including 0.1.1, 0.1.2 and rollback to 0.1.0. A session, preference, favorite and bounded read survived. Isolate old releases before rollback because they lack the new identity policies. | tests/historical.py |
| Login | PASS · Non-demo TLS with enforced TOTP, missing and reused codes, administrator reset and factor removal, old-session revocation. Demo roles, rate limiting, expiry, protected cookies, CSRF, denied mutations, export controls and logout. | tests/minimal.py, tests/cluster.py, tests/faults.py |
| Data sources | PASS · Secret-backed URI tests for PostgreSQL, MariaDB, MySQL, MongoDB, Redis and Valkey. Discovery, bounded pages, export counts, late offsets, invalid queries and limits, bad credentials, DNS, refused connection, incompatible TLS and reconnect. The PostgreSQL Secret changed to invalid then valid without a restart. | tests/adapter_edges.py, tests/engines.py |
| Browser | PASS · Chromium, desktop and mobile viewports on single and HA. 13 views per pass, 230 fixture rows or keys reconciled per pass, no unexpected console or HTTP errors. Extra MySQL and Valkey checks used 24 records each. Keyboard, navigation, themes, audit filters, empty, stale, role, offline and recovery states were sampled. | tests/browser.py, tests/states.py, tests/edge_browser.py |
| Recovery | PASS · One portal pod replaced. A separate voluntary eviction allowed 157 successful reads through the surviving replica in 45 seconds. A different MongoDB primary was elected and returned 36 customers. Single PostgreSQL writer replacement recovered in 2.29 s. A separate caught-up standby was promoted manually after fencing its writer, with session read and preference update in 2.65 s. | tests/cluster.py, tests/eviction.py, tests/pressure.py, tests/promotion.py |
| Data integrity | PASS · Restored portal metadata and fixture PostgreSQL dumps, MariaDB tables, MongoDB archive and Redis RDB separately. Credential revocation and a lock deadline were followed by successful reads. | tests/recovery.py |
| Bounded load | PASS · Eight sessions completed 256 operations including 64 exports in 10.74 s. Median 191.65 ms and p95 271.4 ms. A deliberate 20-request lock storm produced 8 busy responses and 12 timeouts. The next read succeeded. These are local observations, not service objectives. | tests/pressure.py |
| Security | PASS for local vulnerability checks · Zero image matches in Trivy and Grype including all-layer and SBOM checks. Syft CycloneDX inventory. Go vulnerability, dependency, vet and redacted Gitleaks checks. KSV-0125 remains a Medium registry trust finding, unsuppressed. See [scan notes](../SECURITY-SCAN-NOTES.md). | Go race suite, image and filesystem scans |

## Continuous read regression

The old process stopped before Service routing converged. During a configuration upgrade and rollback against 0.1.2 an in-cluster viewer had four connection errors in 116 attempts. The 0.1.3 client completed 277 fresh TLS reads in 82 seconds with no retries or failures, including 85 in the upgrade window and 81 during rollback. The same session remained valid. The first test harness completed the requests but failed to serialize the evidence. The reported counts use the complete rerun. See tests/rolling.py and tests/rolloutprobe/main.go. These transitions used two replicas already running the same new binary. Earlier processes still need a maintenance window.

Helm 3 and 4 both transitioned from a chart-managed service account to the namespace default without leaving a stale account reference. The portal pods continued to disable API token mounting. Long mobile audit pages are recorded in sequential screenshots to respect the browser bitmap limit.

## Fixtures, mocks and rendering

| Scope | Result |
|---|---|
| PostgreSQL concurrency and application contracts | PASS · Race-enabled Go tests with a real isolated PostgreSQL schema. Twelve concurrent initializers, persisted metadata, corrupt file handling, bounded results, escaping, source restrictions and request validation. |
| Identity | PASS · Mock discovery, PKCE, signed token validation, nonce, replay, expiration, issuer and audience checks, missing group and MFA denial, issuer outage and shared PostgreSQL session. Only the configured claim shapes were exercised. |
| Managed connections | PASS · 14 protocol selection, URI, TLS and address-policy fixtures using reserved destinations. A local TLS server tested CA and hostname checks and required a client certificate. No cloud API or vendor authentication was exercised. |
| Advisor | PASS · Twelve synthetic findings, evidence fields, empty and false-positive controls, change review and timing comparison. A live plan and operator decisions supplement the fixtures. Changes are applied externally by a DBA. |
| Profiles | PASS · 386 Helm checks including invalid settings. Kubernetes, Kind, Minikube, K3s, Rancher, OpenShift, GKE, AKS and EKS overlays rendered. Only Kind was installed live. |

## Boundaries and remaining work

- **Implemented, unverified in production** — Site-specific ingress and certificate rotation, enforcing CNI policy, service-account integration, provider logout, individual database trust chains and driver-specific denial cases. The test used single-node caches. No claim of automatic writer failover, cross-zone behavior, long-duration soak, physical node drain, exhaustive accessibility coverage or every permutation of every control.
- **Planned** — SAML, native SQL Server, Oracle, SQLite, Cassandra/ScyllaDB, Elasticsearch/OpenSearch, ClickHouse, DynamoDB, BigQuery, Snowflake and native Cosmos DB. No cloud IAM database token refresh. PITR and cache failover require external database tooling. Source writes and automatic tuning are outside the read-only product.
- **Blocked on external facilities** — Live federation needs an approved test issuer, registered redirect, mapped accounts and locally provisioned client credentials. Hosted database testing needs isolated endpoints, CA material, egress access and restricted readers. Each non-Kind platform requires an approved cluster, storage, ingress and policy controllers. Keep credentials outside reports.
- **Public gate pending** — Require signed digests, public anonymous retrieval, exact-release installs and smoke tests, zero Actions, Artifact Hub version, ownership, signature, values schema, README, changelog and a completed zero-vulnerability report before public certification. Check for an existing Official request first.
