# SchemaAtlas 0.1.0 · NOT CERTIFIED

December 31, 2026 · Linux amd64 release checks. This record covers the local exercises. See the GitHub release for public verification status. No vendor endorsement, universal compatibility or production availability guarantee is implied.

## Tested artifact and scope

| Item | Evidence |
|---|---|
| Candidate | Dockerfile build, local/schema-atlas:release-check, 24,931,679 bytes |
| Manifest | `sha256:5d7638c33288bb6041797eb9379102c08f522882f5d72a9fadfa797464e75d8f` |
| Running config on three pods | `sha256:fec287cdd4be097c2787e126679265e99e5526ea443f7fb27ab3d2db2cec7848` |
| Signed chart archive | schema-atlas-0.1.0.tgz, SHA-256 `c09e15df917452b1253f82b828fab590bcc027023368d88502a9b06617622765`. OCI manifest `sha256:a233cb3d52f33edf9949e5c95ce832e8f6e8643939bc373b46797ce3fb69b4f6`. The metadata update preserved the rendered manifests. |
| Platform | WSL2, one local Kind Kubernetes 1.37 cluster, two workers, enforced restricted Pod Security, no cloud or multi-zone claim |
| Main installations | Single retained PVC and two replicas across workers using shared PostgreSQL. Both sets of manifests matched the packaged chart rendered by Helm 3 and 4. |
| Identity | Arbitrary UID 1000123456 with group 0 in single mode. Non-root, read-only root, all capabilities dropped, no privilege escalation, RuntimeDefault seccomp and no API token on portal pods. |
| Security | Trivy and Grype each reported zero image vulnerability matches. Syft CycloneDX generated. govulncheck reported zero. KSV-0125 Medium is documented and unsuppressed. See [notes](../SECURITY-SCAN-NOTES.md). |

## Adapter truth table

| Adapter | Status | Test boundary |
|---|---|---|
| MongoDB | VERIFIED LIVE | Two collections, 36 customers and 36 events, indexes, aggregation, plan, three members and election |
| PostgreSQL | VERIFIED LIVE | 48 orders and 48 shipments, indexes, read-only transaction, estimated plan, timeout, authentication refusal and recovery |
| MariaDB | VERIFIED LIVE | 30 inventory rows, 15 West rows, masked read, export, plan, backup and restore |
| Redis | VERIFIED LIVE | 32 synthetic keys, SCAN, TTL, masked values, export, RDB restore. No explain capability |
| MySQL | VERIFIED LIVE | Separate native 8.4 test with 24 rows, discovery, page, read, plan, export, advisor and audit. No HA claim |
| Valkey | VERIFIED LIVE | Separate native test with 24 keys, discovery, page, masked read, export, advisor and audit. No explain capability or HA claim |
| SQL Server, Oracle, SQLite | PLANNED | No driver in this build |
| Cassandra, ScyllaDB | PLANNED | No driver in this build |
| Elasticsearch, OpenSearch, ClickHouse | PLANNED | No driver in this build |
| DynamoDB, BigQuery, Snowflake, Azure Cosmos DB | PLANNED | No driver or approved cloud integration lab |

VERIFIED LIVE means the listed behaviors ran against a native database. It does not extend to every version, TLS mode, database topology or privilege combination.

## Results

- Helm 3.22.2 and 4.3.3 passed 232 profile and validation checks including the optional engine overlay. Native Go race tests passed, including 18 adapter subtests. Go vet, module verification and redacted Gitleaks scanning passed.

- Four Chromium passes crossed single and HA installations with desktop and mobile sizes. All 13 views were captured in each pass, plus an alternate theme. There were no unexpected HTTP, request or console errors in the final four runs. Each pass checked six datasets with 230 combined records or keys. The optional MySQL and Valkey cases are separate and excluded from the 230.
- The browser exercised eight overview cards, connection tests, drill-downs, object selection, sorting, navigation, pagination, masked search, filtered exports, grid and JSON, supported plans, favorites, saved templates, audit export, advisor decisions, theme switching and logout. Supplemental checks covered keyboard navigation, link destinations, stale refresh with a simulated clock, empty results, role visibility and an intentionally rejected aggregation. The rejection returned the expected HTTP 400.
- Both main profiles passed authenticated requests, secure and HttpOnly cookies, CSRF denial, RBAC, disabled database writes, rate limiting and logout. An isolated installation exercised 15-second session expiry, approved connection activation, invalid credentials, failed TLS negotiation, a service without endpoints and a PVC-preserving upgrade and rollback.
- A login on one portal pod survived its replacement and a read on the other worker. The same session and preferences survived a separate rolling Helm configuration change and rollback. The lab PostgreSQL metadata writer itself is single-instance.
- MongoDB elected another primary. The first positive observation occurred 2.78 seconds after the pod deletion request returned. All 36 customers remained readable. This is a single observation, not a guaranteed outage bound. A locked PostgreSQL read timed out at the configured 150 ms deadline and recovered after release. An intentionally revoked PostgreSQL reader did not interrupt MongoDB access.
- Recovery drills restored PostgreSQL tables, portal metadata, MongoDB documents and indexes, Redis keys and a MariaDB table into isolated destinations. A race-enabled file-store test also verified retention and restoration. The first PostgreSQL fixture had one startup restart. A fresh initialization with the corrected socket mount succeeded with zero restarts.
- All six registered drivers were exercised against a stalled loopback peer and a malformed TLS peer. This simulation does not establish cross-zone isolation, CNI enforcement or service-mesh behavior.
- Windows Edge logged in with the isolated viewer and operator launchers. The original Mongo Portal login still reached its synthetic collection. All six previous loopback URLs retained their baseline responses, including the existing redirect on port 18180.

## Open gates

1. Complete production qualification of the metadata writer, real database CA/rotation workflows, CNI partition testing, retention and backup integration, platform-specific live installs, accessibility and load testing. The lab is one WSL host. Other Kubernetes distributions were rendered only.
2. Additional adapters remain planned. Saved queries are limited to safe templates. Query statistics represent portal activity. There is no comprehensive provider slow-log collection, application of recommendations, complete before/after tuning tracker or verified continuous backup feed. Advisor coverage is limited to implemented evidence rules. No source database mutations are enabled.
3. Both release digests passed local anonymous signature verification. Independent registry verification, Artifact Hub indexing, badges, security report and repeat single and HA tests are required for public validation. KSV-0125 remains a deployment policy decision for each operator.

The local evidence bundle contains per-view screenshots, counts, release checks, the chart archive, SBOM, scanner reports and SHA-256 inventory. Private runbooks, local access files and Kubernetes credentials are excluded from the project.
