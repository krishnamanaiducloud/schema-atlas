# SchemaAtlas 0.1.2 · Local verification record

January 1, 2027 · WSL2, one Linux amd64 Kind cluster, two schedulable workers, isolated synthetic namespace. Public certification remains pending. Earlier reports cover [0.1.1](verification-0.1.1.md) and [0.1.0](verification-0.1.0.md). Do not transfer an earlier version’s badges or vulnerability report to this candidate.

| Local artifact | SHA-256 digest |
|---|---|
| Image manifest | `sha256:64930bc83bb906d36c21bcbacfc00fc119b43992aba7624ff3b2ec5d6b9ae7f1` |
| Chart manifest | `sha256:417054ba70bec15cc46414c1aad91f71cbb02ba4a6bef76a8af9a8ef6a6cd61c` |
| Running image configuration | `sha256:acb30d4d10beb78a83fd8f7eea2b9f031ac6cdd97cf967489557abdd122d6548` |

## Live tests

| Dimension | Result and scope | Evidence to reproduce |
|---|---|---|
| Installation | PASS · Helm 3.22.2 and 4.3.3. Ten fresh constrained installs across one, two and three replicas. Six upgrade, rollback and reinstall cycles. Zero portal container restarts observed at checkpoints. Retained claims reattached. Shared PostgreSQL started on empty databases. Restricted pods, arbitrary UID 1000123456, group 0, read-only root, no API token and HA disruption budgets. | tests/lifecycle.py |
| Compatibility | PASS · Both clients exercised direct and intermediate upgrades from 0.1.0, including 0.1.1 and rollback to 0.1.0. A session, preference, favorite and bounded read survived. Isolate old releases before rollback because they lack the new identity policies. | tests/historical.py |
| Login | PASS · Non-demo TLS with enforced TOTP, missing and reused codes, administrator reset and factor removal, old-session revocation. Demo roles, rate limiting, expiry, protected cookies, CSRF, denied mutations, export controls and logout. | tests/minimal.py, tests/cluster.py, tests/faults.py |
| Data sources | PASS · Secret-backed URI tests for PostgreSQL, MariaDB, MySQL, MongoDB, Redis and Valkey. Discovery, bounded pages, export counts, late offsets, invalid queries and limits, bad credentials, DNS, refused connection, incompatible TLS and reconnect. The PostgreSQL Secret changed to invalid then valid without a restart. | tests/adapter_edges.py, tests/engines.py |
| Browser | PASS · Chromium, desktop and mobile viewports on single and HA. 13 views per pass, 230 fixture rows or keys reconciled per pass, no unexpected console or HTTP errors. Extra MySQL and Valkey checks used 24 records each. Keyboard, navigation, themes, audit filters, empty, stale, role, offline and recovery states were sampled. | tests/browser.py, tests/states.py, tests/edge_browser.py |
| Recovery | PASS · One portal pod replaced. A separate voluntary eviction allowed 162 successful reads through the surviving replica in 45 seconds. A different MongoDB primary was elected and returned 36 customers. Single PostgreSQL writer replacement recovered in 2.40 s. A separate caught-up standby was promoted manually after fencing its writer, with session read and preference update in 2.29 s. | tests/cluster.py, tests/eviction.py, tests/pressure.py, tests/promotion.py |
| Data integrity | PASS · Restored portal metadata and fixture PostgreSQL dumps, MariaDB tables, MongoDB archive and Redis RDB separately. Credential revocation and a lock deadline were followed by successful reads. | tests/recovery.py |
| Bounded load | PASS · Eight sessions completed 256 operations including 64 exports in 8.03 s. Median 118.6 ms and p95 184.0 ms. A deliberate 20-request lock storm produced eight busy responses and twelve timeouts. The next read succeeded. These are local observations, not service objectives. | tests/pressure.py |
| Security | PASS for local vulnerability checks · Zero image matches in Trivy and Grype including all-layer and SBOM checks. Syft CycloneDX inventory. Go vulnerability, dependency, vet and redacted Gitleaks checks. KSV-0125 remains a Medium registry trust finding, unsuppressed. See [scan notes](../SECURITY-SCAN-NOTES.md). | Go race suite, image and filesystem scans |

An earlier adapter check returned 502 during overlapping fault work. Its cause was not conclusively isolated. The full six-engine test passed serially, including invalid and restored credentials. Earlier test passes without the revised image ID were excluded from the installation counts.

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
